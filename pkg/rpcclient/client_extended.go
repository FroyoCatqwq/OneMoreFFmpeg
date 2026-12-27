package rpcclient

import "context"

// Validate invokes /omf.v2.Service/Validate.
func (c *Client) Validate(ctx context.Context, p ValidateParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecValidate, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesTopic invokes /omf.v2.Service/CapabilitiesTopic.
func (c *Client) CapabilitiesTopic(ctx context.Context, p CapabilitiesTopicParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesTopic, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesOptions invokes /omf.v2.Service/CapabilitiesOptions.
func (c *Client) CapabilitiesOptions(ctx context.Context, p CapabilitiesOptionsParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesOptions, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesProfile invokes /omf.v2.Service/CapabilitiesProfile.
func (c *Client) CapabilitiesProfile(ctx context.Context, p CapabilitiesProfileParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesProfile, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesCommonArgs invokes /omf.v2.Service/CapabilitiesCommonArgs.
func (c *Client) CapabilitiesCommonArgs(ctx context.Context, p CapabilitiesCommonArgsParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesCommonArgs, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesInspect invokes /omf.v2.Service/CapabilitiesInspect.
func (c *Client) CapabilitiesInspect(ctx context.Context, p CapabilitiesInspectParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesInspect, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesBatch invokes /omf.v2.Service/CapabilitiesBatch.
func (c *Client) CapabilitiesBatch(ctx context.Context, p CapabilitiesBatchParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesBatch, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesCheckArgs invokes /omf.v2.Service/CapabilitiesCheckArgs.
func (c *Client) CapabilitiesCheckArgs(ctx context.Context, p CapabilitiesCheckArgsParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesCheckArgs, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// LastDeprecationWarning returns the latest HTTP/1.1 deprecation warning header
// observed from the server, or empty string if none was received.
func (c *Client) LastDeprecationWarning() string {
	if c == nil || c.headerRT == nil {
		return ""
	}
	return c.headerRT.LastDeprecationWarning()
}
