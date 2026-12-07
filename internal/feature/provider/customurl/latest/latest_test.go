package latest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"20261120", "20261120"},
		{"20261120\n", "20261120"},
		{"20261120\r\n", "20261120"},
		{"20261120T153000Z\n", "20261120T153000Z"},
		{"20261120T153000Z\r\n", "20261120T153000Z"},
	} {
		got, err := Parse([]byte(tc.in))
		require.NoError(t, err, tc.in)
		require.Equal(t, tc.want, got)
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"",
		"\n",
		"\r\n",
		"latest",
		"2026-11-20",
		" 20261120",
		"20261120 ",
		"20261120\t",
		"20261120 extra",
		"20261120\n20261121",
		"20261120\r20261121",
		"20261120T153000",
	} {
		_, err := Parse([]byte(in))
		typed, ok := apperrors.As(err)
		require.True(t, ok, in)
		require.Equal(t, apperrors.E7003, typed.Code, in)
	}
}

func TestReadSuccessAndEdgeCases(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, "OneMoreFFmpeg", r.Header.Get("User-Agent"))
			_, _ = w.Write([]byte("20261120T153000Z\n"))
		}))
		defer srv.Close()

		got, err := Read(context.Background(), srv.Client(), srv.URL+"/latest.txt")
		require.NoError(t, err)
		require.Equal(t, "20261120T153000Z", got)
	})

	t.Run("non-2xx status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		_, err := Read(context.Background(), srv.Client(), srv.URL)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E3007, typed.Code)
	})

	t.Run("exceeds size limit", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", maxBytes+1)))
		}))
		defer srv.Close()

		_, err := Read(context.Background(), srv.Client(), srv.URL)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E4004, typed.Code)
	})

	t.Run("empty body", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		_, err := Read(context.Background(), srv.Client(), srv.URL)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E7003, typed.Code)
	})

	t.Run("transport error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		url := srv.URL
		srv.Close()

		_, err := Read(context.Background(), nil, url)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E3007, typed.Code)
	})

	t.Run("invalid request url", func(t *testing.T) {
		_, err := Read(context.Background(), nil, "http://\x7f")
		require.Error(t, err)
	})
}
