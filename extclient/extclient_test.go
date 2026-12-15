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

	skipped := addFault(route, testFault, map[string]string{"app": "checkout"}, map[string]*apinetv1.StringMatch{"x-test": exactHeader("yes")})

	require.Equal(t, 1, skipped)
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

		skipped := addFault(route, testFault, map[string]string{"a": "1", "app": "checkout", "team": "shop", "z": "2"}, nil)

		require.Equal(t, 1, skipped)
		require.Len(t, route.Match, 1)
		assert.Equal(t, map[string]string{"a": "1", "app": "checkout", "team": "shop", "z": "2"}, route.Match[0].SourceLabels)
	}
}

func TestAddFaultReportsARouteWithoutMatchingEntries(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{SourceLabels: map[string]string{"env": "prod"}},
	}}

	assert.Equal(t, 1, addFault(route, testFault, map[string]string{"env": "dev"}, nil))
	assert.Empty(t, route.Match)
}

func TestAddFaultWithoutFiltersKeepsTheRouteAsItIs(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{SourceLabels: map[string]string{"env": "prod"}},
	}}

	require.Zero(t, addFault(route, testFault, nil, nil))
	assert.Equal(t, map[string]string{"env": "prod"}, route.Match[0].SourceLabels)
}

func TestAddFaultDoesNotShareTheConfiguredMaps(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{{}, {}}}
	sourceLabels := map[string]string{"app": "checkout"}

	require.Zero(t, addFault(route, testFault, sourceLabels, nil))
	route.Match[0].SourceLabels["extra"] = "x"

	assert.Equal(t, map[string]string{"app": "checkout"}, route.Match[1].SourceLabels)
	assert.Equal(t, map[string]string{"app": "checkout"}, sourceLabels)
}

func prefixHeader(value string) *apinetv1.StringMatch {
	return &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Prefix{Prefix: value}}
}

func regexHeader(value string) *apinetv1.StringMatch {
	return &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Regex{Regex: value}}
}

func TestAddFaultDropsAnEntryRequiringAnotherHeaderValue(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{Headers: map[string]*apinetv1.StringMatch{"x-user": exactHeader("peter")}},
		{Uri: &apinetv1.StringMatch{MatchType: &apinetv1.StringMatch_Prefix{Prefix: "/health"}}},
	}}

	skipped := addFault(route, testFault, map[string]string{"app": "checkout"}, map[string]*apinetv1.StringMatch{"x-user": exactHeader("tom")})

	require.Equal(t, 1, skipped)
	require.Len(t, route.Match, 1, "the entry for x-user=peter must not be rewritten to match x-user=tom")
	assert.Equal(t, "/health", route.Match[0].Uri.GetPrefix())
	assert.Equal(t, "tom", route.Match[0].Headers["x-user"].GetExact())
	assert.Equal(t, map[string]string{"app": "checkout"}, route.Match[0].SourceLabels)
}

func TestAddFaultLeavesADroppedEntryUntouched(t *testing.T) {
	entry := &apinetv1.HTTPMatchRequest{Headers: map[string]*apinetv1.StringMatch{"x-user": exactHeader("peter")}}
	headers := map[string]*apinetv1.StringMatch{"x-a": exactHeader("1"), "x-b": exactHeader("2"), "x-user": exactHeader("tom"), "x-z": exactHeader("3")}

	for range 50 {
		assert.False(t, restrictMatch(entry, map[string]string{"app": "checkout"}, headers))
		assert.Len(t, entry.Headers, 1)
		assert.Empty(t, entry.SourceLabels)
	}
}

func TestAddFaultKeepsOtherHeadersOfAnEntry(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{Headers: map[string]*apinetv1.StringMatch{"x-tenant": exactHeader("acme")}},
	}}

	require.Zero(t, addFault(route, testFault, nil, map[string]*apinetv1.StringMatch{"x-user": exactHeader("tom")}))
	assert.Equal(t, "acme", route.Match[0].Headers["x-tenant"].GetExact())
	assert.Equal(t, "tom", route.Match[0].Headers["x-user"].GetExact())
}

func TestNarrowHeaderMatch(t *testing.T) {
	tests := []struct {
		name       string
		existing   *apinetv1.StringMatch
		configured *apinetv1.StringMatch
		want       *apinetv1.StringMatch
	}{
		{"no existing match", nil, exactHeader("tom"), exactHeader("tom")},
		{"existing match without a type", &apinetv1.StringMatch{}, exactHeader("tom"), exactHeader("tom")},
		{"same exact value", exactHeader("tom"), exactHeader("tom"), exactHeader("tom")},
		{"other exact value", exactHeader("peter"), exactHeader("tom"), nil},
		{"exact within configured prefix", exactHeader("tom"), prefixHeader("to"), exactHeader("tom")},
		{"exact outside configured prefix", exactHeader("peter"), prefixHeader("to"), nil},
		{"exact matching configured regex", exactHeader("tom"), regexHeader("t.m"), exactHeader("tom")},
		{"exact only partly matching configured regex", exactHeader("tommy"), regexHeader("t.m"), nil},
		{"exact not matching configured regex", exactHeader("peter"), regexHeader("t.m"), nil},
		{"exact with invalid configured regex", exactHeader("tom"), regexHeader("t("), nil},
		{"configured exact within prefix", prefixHeader("to"), exactHeader("tom"), exactHeader("tom")},
		{"configured exact outside prefix", prefixHeader("pe"), exactHeader("tom"), nil},
		{"configured prefix is longer", prefixHeader("t"), prefixHeader("to"), prefixHeader("to")},
		{"configured prefix is shorter", prefixHeader("tom"), prefixHeader("to"), prefixHeader("tom")},
		{"unrelated prefixes", prefixHeader("pe"), prefixHeader("to"), nil},
		{"prefix and configured regex", prefixHeader("to"), regexHeader("t.m"), nil},
		{"configured exact matching regex", regexHeader("t.m"), exactHeader("tom"), exactHeader("tom")},
		{"configured exact not matching regex", regexHeader("t.m"), exactHeader("peter"), nil},
		{"regex and configured prefix", regexHeader("t.m"), prefixHeader("to"), nil},
		{"existing empty prefix", prefixHeader(""), regexHeader("t.m"), regexHeader("t.m")},
		{"existing catch-all regex", regexHeader("*"), exactHeader("tom"), exactHeader("tom")},
		{"existing catch-all regex and configured prefix", regexHeader(".*"), prefixHeader("to"), prefixHeader("to")},
		{"configured catch-all regex", prefixHeader("to"), regexHeader(".*"), prefixHeader("to")},
		{"same regex", regexHeader("t.m"), regexHeader("t.m"), regexHeader("t.m")},
		{"other regex", regexHeader("t.m"), regexHeader("to."), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := narrowHeaderMatch(tt.existing, tt.configured)

			require.Equal(t, tt.want != nil, ok)
			if tt.want != nil {
				assert.Equal(t, tt.want.GetMatchType(), got.GetMatchType())
			}
		})
	}
}

func TestAddFaultDoesNotShareTheConfiguredHeaders(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{{}, {}}}
	headers := map[string]*apinetv1.StringMatch{"x-user": exactHeader("tom")}

	require.Zero(t, addFault(route, testFault, nil, headers))

	assert.NotSame(t, headers["x-user"], route.Match[0].Headers["x-user"])
	assert.NotSame(t, route.Match[0].Headers["x-user"], route.Match[1].Headers["x-user"])
}

func TestAddFaultFindsAHeaderWhateverItsCase(t *testing.T) {
	route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
		{Headers: map[string]*apinetv1.StringMatch{"x-user": exactHeader("peter")}},
		{Headers: map[string]*apinetv1.StringMatch{"x-user": prefixHeader("to")}},
	}}

	skipped := addFault(route, testFault, nil, map[string]*apinetv1.StringMatch{"X-User": exactHeader("tom")})

	require.Equal(t, 1, skipped)
	require.Len(t, route.Match, 1)
	require.Len(t, route.Match[0].Headers, 1, "the entry keeps one requirement for the header, under its own spelling")
	assert.Equal(t, "tom", route.Match[0].Headers["x-user"].GetExact())
}

func TestAddFaultDropsAnEntryExcludingTheConfiguredHeader(t *testing.T) {
	tests := []struct {
		name        string
		without     *apinetv1.StringMatch
		configured  *apinetv1.StringMatch
		wantSkipped int
	}{
		{"same exact value", exactHeader("tom"), exactHeader("tom"), 1},
		{"other exact value", exactHeader("peter"), exactHeader("tom"), 0},
		{"header must be absent", &apinetv1.StringMatch{}, exactHeader("tom"), 1},
		{"catch-all regex", regexHeader("*"), prefixHeader("to"), 1},
		{"prefix covering the exact value", prefixHeader("to"), exactHeader("tom"), 1},
		{"prefix covering the prefix", prefixHeader("t"), prefixHeader("to"), 1},
		{"prefix covering part of the prefix", prefixHeader("tom"), prefixHeader("to"), 0},
		{"regex covering the exact value", regexHeader("t.m"), exactHeader("tom"), 1},
		{"same regex", regexHeader("t.m"), regexHeader("t.m"), 1},
		{"exact value and empty regex", exactHeader("peter"), regexHeader(""), 0},
		{"other regex", regexHeader("t.m"), regexHeader("to."), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			route := &apinetv1.HTTPRoute{Match: []*apinetv1.HTTPMatchRequest{
				{WithoutHeaders: map[string]*apinetv1.StringMatch{"X-User": tt.without}},
			}}

			assert.Equal(t, tt.wantSkipped, addFault(route, testFault, nil, map[string]*apinetv1.StringMatch{"x-user": tt.configured}))
		})
	}
}
