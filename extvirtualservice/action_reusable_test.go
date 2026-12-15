// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extvirtualservice

import (
	"context"
	"github.com/google/uuid"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-istio/extclient"
	"github.com/steadybit/extension-istio/extconfig"
	"github.com/steadybit/extension-kit/extutil"
	"github.com/stretchr/testify/require"
	networkingv1 "istio.io/api/networking/v1"
	apinetworkingv1 "istio.io/client-go/pkg/apis/networking/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"testing"
)

func Test_start_fails_without_http_routes(t *testing.T) {
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client

	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			ObjectMeta: v1.ObjectMeta{Name: "tcp-only", Namespace: "default"},
			Spec: networkingv1.VirtualService{
				Tcp: []*networkingv1.TCPRoute{{}},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	state := ActionState{Namespace: "default", Name: "tcp-only", FaultyRoutePrefix: "steadybit-injected-fault_x", Fault: &networkingv1.HTTPFaultInjection{}}
	_, err = startVirtualServiceFault(context.TODO(), &state)
	require.ErrorContains(t, err, "has no HTTP routes")
}

func Test_attackLifecycle(t *testing.T) {
	// General preparation
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client
	extconfig.Config.ClusterName = "development"

	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			TypeMeta: v1.TypeMeta{
				Kind:       "VirtualService",
				APIVersion: "apinetworkingv1",
			},
			ObjectMeta: v1.ObjectMeta{
				Name:      "shop",
				Namespace: "default",
			},
			Spec: networkingv1.VirtualService{
				Http: []*networkingv1.HTTPRoute{
					{
						Name: "test-route-1",
						Match: []*networkingv1.HTTPMatchRequest{
							{
								Headers: map[string]*networkingv1.StringMatch{
									"Content-Type": {
										MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
									},
								},
								SourceLabels: map[string]string{
									"env": "prod",
								},
							},
						},
					},
					{
						Name: "test-route-2",
					},
				},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	// Prepare call
	prepareRequest := extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
		ExecutionId: uuid.MustParse("22955847-b455-461d-8f9b-61ef1ef05060"),
		Target: &action_kit_api.Target{
			Attributes: map[string][]string{
				"k8s.namespace":              {"default"},
				"istio.virtual-service.name": {"shop"},
			},
		},
		Config: map[string]any{
			"delay":            5000.0,
			"percentage":       69.0,
			"sourceLabels":     []any{},
			"headers":          []any{},
			"headersMatchType": "exact",
		},
	})
	state := ActionState{}
	err = prepareVirtualServiceFault(&state, prepareRequest, toHTTPDelayFault)
	require.NoError(t, err)

	// Start call
	result, err := startVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)
	require.Nil(t, result, "every route gets the fault, so there is nothing to report")

	// Check that the VirtualService has a configured fault
	vs, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 4)
	require.Equal(t, "steadybit-injected-fault_22955847-b455-461d-8f9b-61ef1ef05060_0", vs.Spec.Http[0].Name)
	require.NotNil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-1", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[1].Match)
	require.Equal(t, "steadybit-injected-fault_22955847-b455-461d-8f9b-61ef1ef05060_1", vs.Spec.Http[2].Name)
	require.NotNil(t, vs.Spec.Http[2].Fault)
	require.Len(t, vs.Spec.Http[2].Match, 0)
	require.Equal(t, "test-route-2", vs.Spec.Http[3].Name)
	require.Nil(t, vs.Spec.Http[3].Fault)
	require.Len(t, vs.Spec.Http[3].Match, 0)

	// Stop call
	err = stopVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)

	// Check that the faults were removed from the VirtualService resource
	vs, err = clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 2)
	require.Equal(t, "test-route-1", vs.Spec.Http[0].Name)
	require.Nil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-2", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Len(t, vs.Spec.Http[1].Match, 0)
}

func Test_attackLifecycle_with_client_restriction(t *testing.T) {
	// General preparation
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client
	extconfig.Config.ClusterName = "development"

	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			TypeMeta: v1.TypeMeta{
				Kind:       "VirtualService",
				APIVersion: "apinetworkingv1",
			},
			ObjectMeta: v1.ObjectMeta{
				Name:      "shop",
				Namespace: "default",
			},
			Spec: networkingv1.VirtualService{
				Http: []*networkingv1.HTTPRoute{
					{
						Name: "test-route-1",
						Match: []*networkingv1.HTTPMatchRequest{
							{
								Headers: map[string]*networkingv1.StringMatch{
									"Content-Type": {
										MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
									},
								},
								SourceLabels: map[string]string{
									"env": "prod",
								},
							},
						},
					},
					{
						Name: "test-route-2",
					},
				},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	// Prepare call
	prepareRequest := extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
		ExecutionId: uuid.MustParse("22955847-b455-461d-8f9b-61ef1ef05060"),
		Target: &action_kit_api.Target{
			Attributes: map[string][]string{
				"k8s.namespace":              {"default"},
				"istio.virtual-service.name": {"shop"},
			},
		},
		Config: map[string]any{
			"delay":      5000.0,
			"percentage": 69.0,
			"sourceLabels": []any{
				map[string]any{"key": "env", "value": "prod"},
			},
			"headers": []any{
				map[string]any{"key": "Accept", "value": "application/json"},
			},
			"headersMatchType": "exact",
		},
	})
	state := ActionState{}
	err = prepareVirtualServiceFault(&state, prepareRequest, toHTTPDelayFault)
	require.NoError(t, err)

	// Start call
	_, err = startVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)

	// Check that the VirtualService has a configured fault
	vs, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 4)
	require.Equal(t, "steadybit-injected-fault_22955847-b455-461d-8f9b-61ef1ef05060_0", vs.Spec.Http[0].Name)
	require.NotNil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
				"Accept": {
					MatchType: &networkingv1.StringMatch_Exact{Exact: "application/json"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-1", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[1].Match)
	require.Equal(t, "steadybit-injected-fault_22955847-b455-461d-8f9b-61ef1ef05060_1", vs.Spec.Http[2].Name)
	require.NotNil(t, vs.Spec.Http[2].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Accept": {
					MatchType: &networkingv1.StringMatch_Exact{Exact: "application/json"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[2].Match)
	require.Equal(t, "test-route-2", vs.Spec.Http[3].Name)
	require.Nil(t, vs.Spec.Http[3].Fault)
	require.Len(t, vs.Spec.Http[3].Match, 0)

	// Stop call
	err = stopVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)

	// Check that the faults were removed from the VirtualService resource
	vs, err = clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 2)
	require.Equal(t, "test-route-1", vs.Spec.Http[0].Name)
	require.Nil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-2", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Len(t, vs.Spec.Http[1].Match, 0)
}

func Test_attackLifecycle_with_source_label(t *testing.T) {
	// General preparation
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client
	extconfig.Config.ClusterName = "development"

	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			TypeMeta: v1.TypeMeta{
				Kind:       "VirtualService",
				APIVersion: "apinetworkingv1",
			},
			ObjectMeta: v1.ObjectMeta{
				Name:      "shop",
				Namespace: "default",
			},
			Spec: networkingv1.VirtualService{
				Http: []*networkingv1.HTTPRoute{
					{
						Name: "test-route-1",
						Match: []*networkingv1.HTTPMatchRequest{
							{
								Headers: map[string]*networkingv1.StringMatch{
									"Content-Type": {
										MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
									},
								},
								SourceLabels: map[string]string{
									"env": "dev",
								},
							},
						},
					},
					{
						Name: "test-route-2",
						Match: []*networkingv1.HTTPMatchRequest{
							{
								Headers: map[string]*networkingv1.StringMatch{
									"Content-Type": {
										MatchType: &networkingv1.StringMatch_Regex{Regex: "text/prod.*"},
									},
								},
								SourceLabels: map[string]string{
									"env": "prod",
								},
							},
						},
					},
				},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	// Prepare call
	prepareRequest := extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
		ExecutionId: uuid.MustParse("22955847-b455-461d-8f9b-61ef1ef05060"),
		Target: &action_kit_api.Target{
			Attributes: map[string][]string{
				"k8s.namespace":              {"default"},
				"istio.virtual-service.name": {"shop"},
			},
		},
		Config: map[string]any{
			"delay":      5000.0,
			"percentage": 69.0,
			"sourceLabels": []any{
				map[string]any{"key": "env", "value": "dev"},
			},
			"headers":          []any{},
			"headersMatchType": "exact",
		},
	})
	state := ActionState{}
	err = prepareVirtualServiceFault(&state, prepareRequest, toHTTPDelayFault)
	require.NoError(t, err)

	// Start call
	result, err := startVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, *result.Messages, 1)
	require.Equal(t, action_kit_api.Warn, *(*result.Messages)[0].Level)
	require.Equal(t, `No fault injected into HTTP route "test-route-2" of VirtualService shop in namespace default: what it matches can't be combined with the configured source labels and headers.`, (*result.Messages)[0].Message)

	// Check that the VirtualService has a configured fault
	vs, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	// test-route-2 only matches env=prod, so it can't match requests from env=dev and gets no fault (CF-1061).
	require.Len(t, vs.Spec.Http, 3)
	require.Equal(t, "steadybit-injected-fault_22955847-b455-461d-8f9b-61ef1ef05060_0", vs.Spec.Http[0].Name)
	require.NotNil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "dev",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-1", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "dev",
			},
		},
	}, vs.Spec.Http[1].Match)
	require.Equal(t, "test-route-2", vs.Spec.Http[2].Name)
	require.Nil(t, vs.Spec.Http[2].Fault)
	require.Len(t, vs.Spec.Http[2].Match, 1)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/prod.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "prod",
			},
		},
	}, vs.Spec.Http[2].Match)

	// Stop call
	err = stopVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)

	// Check that the faults were removed from the VirtualService resource
	vs, err = clientset.
		NetworkingV1().
		VirtualServices("default").
		Get(context.Background(), "shop", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 2)
	require.Equal(t, "test-route-1", vs.Spec.Http[0].Name)
	require.Nil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, []*networkingv1.HTTPMatchRequest{
		{
			Headers: map[string]*networkingv1.StringMatch{
				"Content-Type": {
					MatchType: &networkingv1.StringMatch_Regex{Regex: "text/.*"},
				},
			},
			SourceLabels: map[string]string{
				"env": "dev",
			},
		},
	}, vs.Spec.Http[0].Match)
	require.Equal(t, "test-route-2", vs.Spec.Http[1].Name)
	require.Nil(t, vs.Spec.Http[1].Fault)
	require.Len(t, vs.Spec.Http[1].Match, 1)
}

func Test_start_fails_when_every_route_matches_other_source_label_values(t *testing.T) {
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client

	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			ObjectMeta: v1.ObjectMeta{Name: "prod-only", Namespace: "default"},
			Spec: networkingv1.VirtualService{
				Http: []*networkingv1.HTTPRoute{{
					Name:  "prod",
					Match: []*networkingv1.HTTPMatchRequest{{SourceLabels: map[string]string{"env": "prod"}}},
				}},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	state := ActionState{Namespace: "default", Name: "prod-only", FaultyRoutePrefix: "steadybit-injected-fault_x", Fault: &networkingv1.HTTPFaultInjection{}, SourceLabels: map[string]string{"env": "dev"}}
	_, err = startVirtualServiceFault(context.TODO(), &state)
	require.ErrorContains(t, err, "no HTTP route of the VirtualService prod-only in namespace default can be combined with the configured source labels and headers")

	vs, err := clientset.NetworkingV1().VirtualServices("default").Get(context.Background(), "prod-only", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 1, "the VirtualService must stay unchanged")
}

func Test_start_skips_routes_requiring_other_header_values(t *testing.T) {
	stopCh := make(chan struct{})
	defer close(stopCh)
	client, clientset := getTestClient(t, stopCh)
	extclient.Istio = client

	exact := func(value string) *networkingv1.StringMatch {
		return &networkingv1.StringMatch{MatchType: &networkingv1.StringMatch_Exact{Exact: value}}
	}
	_, err := clientset.
		NetworkingV1().
		VirtualServices("default").
		Create(context.Background(), &apinetworkingv1.VirtualService{
			ObjectMeta: v1.ObjectMeta{Name: "per-user", Namespace: "default"},
			Spec: networkingv1.VirtualService{
				Http: []*networkingv1.HTTPRoute{
					{
						Name:  "peter",
						Match: []*networkingv1.HTTPMatchRequest{{Headers: map[string]*networkingv1.StringMatch{"x-user": exact("peter")}}},
					},
					{
						Match: []*networkingv1.HTTPMatchRequest{
							{Headers: map[string]*networkingv1.StringMatch{"x-user": exact("paul")}},
							{Headers: map[string]*networkingv1.StringMatch{"x-tenant": exact("acme")}},
						},
					},
					{Name: "default"},
				},
			},
		}, v1.CreateOptions{})
	require.NoError(t, err)

	state := ActionState{Namespace: "default", Name: "per-user", FaultyRoutePrefix: "steadybit-injected-fault_x", Fault: &networkingv1.HTTPFaultInjection{}, Headers: map[string]*networkingv1.StringMatch{"x-user": exact("tom")}}
	result, err := startVirtualServiceFault(context.TODO(), &state)
	require.NoError(t, err)

	require.NotNil(t, result)
	require.Len(t, *result.Messages, 2)
	require.Equal(t, `No fault injected into HTTP route "peter" of VirtualService per-user in namespace default: what it matches can't be combined with the configured source labels and headers.`, (*result.Messages)[0].Message)
	require.Equal(t, `Fault injected into HTTP route #2 of VirtualService per-user in namespace default for only 1 of its 2 match entries: the others can't be combined with the configured source labels and headers.`, (*result.Messages)[1].Message)

	vs, err := clientset.NetworkingV1().VirtualServices("default").Get(context.Background(), "per-user", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 5)

	// The route for Peter's requests gets no fault and still only matches Peter's requests.
	require.Equal(t, "peter", vs.Spec.Http[0].Name)
	require.Nil(t, vs.Spec.Http[0].Fault)
	require.Equal(t, "peter", vs.Spec.Http[0].Match[0].Headers["x-user"].GetExact())

	// Of the second route, only the entry that Tom's requests can match gets the fault.
	require.Equal(t, "steadybit-injected-fault_x_1", vs.Spec.Http[1].Name)
	require.NotNil(t, vs.Spec.Http[1].Fault)
	require.Len(t, vs.Spec.Http[1].Match, 1)
	require.Equal(t, "acme", vs.Spec.Http[1].Match[0].Headers["x-tenant"].GetExact())
	require.Equal(t, "tom", vs.Spec.Http[1].Match[0].Headers["x-user"].GetExact())
	require.Nil(t, vs.Spec.Http[2].Fault)
	require.Len(t, vs.Spec.Http[2].Match, 2)

	require.Equal(t, "steadybit-injected-fault_x_2", vs.Spec.Http[3].Name)
	require.NotNil(t, vs.Spec.Http[3].Fault)
	require.Equal(t, "tom", vs.Spec.Http[3].Match[0].Headers["x-user"].GetExact())
	require.Equal(t, "default", vs.Spec.Http[4].Name)
	require.Nil(t, vs.Spec.Http[4].Fault)

	require.NoError(t, stopVirtualServiceFault(context.TODO(), &state))
	vs, err = clientset.NetworkingV1().VirtualServices("default").Get(context.Background(), "per-user", v1.GetOptions{})
	require.NoError(t, err)
	require.Len(t, vs.Spec.Http, 3)
}
