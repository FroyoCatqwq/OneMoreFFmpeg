//go:build windows

package output

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuditP0_WindowsPipeQueryFailureDoesNotCancel(t *testing.T) {
	t.Run("transient_query_error_recovers_without_cancel", func(t *testing.T) {
		var calls atomic.Int32
		query := func() pipeStateResult {
			switch calls.Add(1) {
			case 1:
				return pipeStateResult{State: filePipeConnectedState, Valid: true}
			case 2, 3:
				// Generic non-pipe NTSTATUS (e.g. STATUS_ACCESS_DENIED = 0xC0000022).
				return pipeStateResult{NTStatus: 0xC0000022, Valid: false}
			default:
				return pipeStateResult{State: filePipeConnectedState, Valid: true}
			}
		}

		watchCtx, pipeClosed, stop := watchPipeLoop(t.Context(), 10*time.Millisecond, 3, query)
		defer stop()

		time.Sleep(80 * time.Millisecond)
		assert.False(t, pipeClosed(), "transient query failure must not mark pipeClosed")
		assert.NoError(t, watchCtx.Err(), "transient query failure must not cancel watchCtx")
		assert.GreaterOrEqual(t, calls.Load(), int32(4))
	})

	t.Run("persistent_non_pipe_query_errors_stop_polling_without_cancel", func(t *testing.T) {
		var calls atomic.Int32
		query := func() pipeStateResult {
			if calls.Add(1) == 1 {
				return pipeStateResult{State: filePipeConnectedState, Valid: true}
			}
			return pipeStateResult{NTStatus: 0xC0000001, Valid: false} // STATUS_UNSUCCESSFUL
		}

		watchCtx, pipeClosed, stop := watchPipeLoop(t.Context(), 10*time.Millisecond, 3, query)
		defer stop()

		time.Sleep(100 * time.Millisecond)
		assert.False(t, pipeClosed(), "persistent non-pipe query errors must not fake broken pipe")
		assert.NoError(t, watchCtx.Err(), "persistent non-pipe query errors must not cancel active work")
		assert.Equal(t, int32(4), calls.Load(), "polling should stop after initial + 3 consecutive failures")
	})

	t.Run("confirmed_broken_pipe_ntstatus_cancels_promptly", func(t *testing.T) {
		var calls atomic.Int32
		query := func() pipeStateResult {
			if calls.Add(1) == 1 {
				return pipeStateResult{State: filePipeConnectedState, Valid: true}
			}
			return pipeStateResult{NTStatus: statusPipeBroken, Valid: false}
		}

		watchCtx, pipeClosed, stop := watchPipeLoop(t.Context(), 10*time.Millisecond, 3, query)
		defer stop()

		select {
		case <-watchCtx.Done():
			require.ErrorIs(t, watchCtx.Err(), context.Canceled)
			assert.True(t, pipeClosed())
		case <-time.After(time.Second):
			t.Fatal("confirmed STATUS_PIPE_BROKEN must cancel watchCtx promptly")
		}
	})

	t.Run("initial_query_error_is_safe_noop", func(t *testing.T) {
		watchCtx, pipeClosed, stop := watchPipeLoop(t.Context(), 10*time.Millisecond, 3, func() pipeStateResult {
			return pipeStateResult{NTStatus: 0xC0000022, Valid: false}
		})
		defer stop()

		assert.False(t, pipeClosed())
		assert.NoError(t, watchCtx.Err())
	})
}
