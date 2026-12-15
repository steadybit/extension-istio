// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extclient

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apinetv1 "istio.io/api/networking/v1"
)

var testFault = &apinetv1.HTTPFaultInjection{Abort: &apinetv1.HTTPFaultInjection_Abort{ErrorType: &apinetv1.HTTPFaultInjection_Abort_HttpStatus{HttpStatus: 503}}}

func exactHeader(value string) *apinetv1.StringMatch {
	return &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Exact{Exact: value}}
}

func TestAddFaultKeepsTheFiltersOnMatchEntriesAfterAConflict(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{SourceLabels: map[string]string{"app": "frontend"}, Uri: &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Prefix{Prefix: "/api"}}},
		{Uri: &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Prefix{Prefix: "/health"}}},
	}}

	ok := addFault(route, testFault, map[string]string{"app": "checkout"}, map[string]*apinetv1.StringMatch{"x-test": exactHeader("yes")})

	require.True(t, ok)
	require.NotNil(t, route.Fault)
	require.Len(t, route.Match, 1, "the /api entry only matches app=frontend and is dropped")
	assert.Equal(t, "/health", route.Match[0].Uri.GetPrefix())
	assert.Equal(t, map[string]string{"app": "checkout"}, route.Match[0].SourceLabels)
	assert.Equal(t, "yes", route.Match[0].Headers["x-test"].GetExact())
}

func TestAddFaultDropsAConflictingEntryWhateverTheLabelOrder(t *testing.T) {
	for range 50 {
		route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
			{SourceLabels: map[string]string{"app": "frontend"}},
			{SourceLabels: map[string]string{"team": "shop"}},
		}}

		ok := addFault(route, testFault, map[string]string{"a": "1", "app": "checkout", "team": "shop", "z": "2"}, nil)

		require.True(t, ok)
		require.Len(t, route.Match, 1)
		assert.Equal(t, map[string]string{"a": "1", "app": "checkout", "team": "shop", "z": "2"}, route.Match[0].SourceLabels)
	}
}

func TestAddFaultReportsARouteWithoutMatchingEntries(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{SourceLabels: map[string]string{"env": "prod"}},
	}}

	assert.False(t, addFault(route, testFault, map[string]string{"env": "dev"}, nil))
}

func TestAddFaultWithoutFiltersKeepsTheRouteAsItIs(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{SourceLabels: map[string]string{"env": "prod"}},
	}}

	require.True(t, addFault(route, testFault, nil, nil))
	assert.Equal(t, map[string]string{"env": "prod"}, route.Match[0].SourceLabels)
}

func TestAddFaultDoesNotShareTheConfiguredMaps(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{{}, {}}}
	sourceLabels := map[string]string{"app": "checkout"}

	require.True(t, addFault(route, testFault, sourceLabels, nil))
	route.Match[0].SourceLabels["extra"] = "x"

	assert.Equal(t, map[string]string{"app": "checkout"}, route.Match[1].SourceLabels)
	assert.Equal(t, map[string]string{"app": "checkout"}, sourceLabels)
}
