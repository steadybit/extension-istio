// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extvirtualservice

import (
	"context"
	"fmt"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-istio/extclient"
	extension_kit "github.com/steadybit/extension-kit"
	"github.com/steadybit/extension-kit/extutil"
	networkingv1 "istio.io/api/networking/v1"
)

type ActionState struct {
	Namespace         string
	Name              string
	FaultyRoutePrefix string
	Fault             *networkingv1.HTTPFaultInjection
	SourceLabels      map[string]string
	Headers           map[string]*networkingv1.StringMatch
}

func getAdvancedTargetingParameters(startOrder int) []action_kit_api.ActionParameter {
	return []action_kit_api.ActionParameter{
		{
			Name:        "headers",
			Label:       "For requests with HTTP headers",
			Description: new("Restrict the fault injection to those HTTP requests that carry all of these HTTP header key/value pairs."),
			Type:        action_kit_api.ActionParameterTypeKeyValue,
			Advanced:    new(true),
			Group:       new(groupTrafficFilter),
			Required:    new(false),
			Order:       new(startOrder + 1),
		},
		{
			Name:        "headersMatchType",
			Label:       "HTTP header match type",
			Description: new("How the header key/value pairs should be matched."),
			Type:        action_kit_api.ActionParameterTypeString,
			Options: new([]action_kit_api.ParameterOption{
				action_kit_api.ExplicitParameterOption{
					Label: "Exact / equality",
					Value: "exact",
				},
				action_kit_api.ExplicitParameterOption{
					Label: "Prefix / starts with",
					Value: "prefix",
				},
				action_kit_api.ExplicitParameterOption{
					Label: "Regular expression (RE2 syntax)",
					Value: "regex",
				},
			}),
			DefaultValue: new("exact"),
			Advanced:     new(true),
			Group:        new(groupTrafficFilter),
			Required:     new(true),
			Order:        new(startOrder + 2),
		},
		{
			Name:        "sourceLabels",
			Label:       "For requests from sources labeled with",
			Description: new("Restrict the fault injection to those HTTP requests coming from source (client) workloads with the given labels."),
			Type:        action_kit_api.ActionParameterTypeKeyValue,
			Advanced:    new(true),
			Group:       new(groupTrafficFilter),
			Required:    new(false),
			Order:       new(startOrder + 3),
			Hint: new(action_kit_api.ActionHint{
				Type:    action_kit_api.HintInfo,
				Content: "If the VirtualService has a list of gateways specified in the top-level `gateways` field, it must include the reserved gateway `mesh` for this field to be applicable.",
			}),
		},
	}
}

func prepareVirtualServiceFault(state *ActionState,
	request action_kit_api.PrepareActionRequestBody,
	toFault func(req action_kit_api.PrepareActionRequestBody) *networkingv1.HTTPFaultInjection) error {

	headers, err := extutil.ToKeyValue(request.Config, "headers")
	if err != nil {
		return extension_kit.ToError("Failed to prepare attack", err)
	}
	headersMatchType := request.Config["headersMatchType"].(string)

	headersWithMatchType := make(map[string]*networkingv1.StringMatch, len(headers))
	for key, value := range headers {
		var match networkingv1.StringMatch
		if headersMatchType == "prefix" {
			match = networkingv1.StringMatch{
				MatchType: &networkingv1.StringMatch_Prefix{
					Prefix: value,
				},
			}
		} else if headersMatchType == "regex" {
			match = networkingv1.StringMatch{
				MatchType: &networkingv1.StringMatch_Regex{
					Regex: value,
				},
			}
		} else {
			match = networkingv1.StringMatch{
				MatchType: &networkingv1.StringMatch_Exact{
					Exact: value,
				},
			}
		}

		headersWithMatchType[key] = &match
	}

	sourceLabels, err := extutil.ToKeyValue(request.Config, "sourceLabels")
	if err != nil {
		return extension_kit.ToError("Failed to prepare attack", err)
	}

	state.Namespace = request.Target.Attributes["k8s.namespace"][0]
	state.Name = request.Target.Attributes["istio.virtual-service.name"][0]
	state.FaultyRoutePrefix = fmt.Sprintf("steadybit-injected-fault_%s", request.ExecutionId)
	state.Fault = toFault(request)
	state.Headers = headersWithMatchType
	state.SourceLabels = sourceLabels
	return nil
}

func startVirtualServiceFault(ctx context.Context, state *ActionState) (*action_kit_api.StartResult, error) {
	skippedRoutes, err := extclient.Istio.AddHTTPFault(ctx, state.Namespace, state.Name, state.FaultyRoutePrefix, state.Fault, state.SourceLabels, state.Headers)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to add HTTP fault to VirtualService %s in namespace %s through Kubernetes API", state.Name, state.Namespace), err)
	}
	if len(skippedRoutes) == 0 {
		return nil, nil
	}

	messages := make([]action_kit_api.Message, 0, len(skippedRoutes))
	for _, skipped := range skippedRoutes {
		message := skippedRouteMessage(state, skipped)
		log.Warn().Msg(message)
		messages = append(messages, action_kit_api.Message{Level: new(action_kit_api.Warn), Message: message})
	}
	return &action_kit_api.StartResult{Messages: &messages}, nil
}

func skippedRouteMessage(state *ActionState, skipped extclient.SkippedRoute) string {
	if skipped.WithoutFault() {
		return fmt.Sprintf("No fault injected into HTTP route %s of VirtualService %s in namespace %s: what it matches can't be combined with the configured source labels and headers.",
			skipped.Route, state.Name, state.Namespace)
	}
	return fmt.Sprintf("Fault injected into HTTP route %s of VirtualService %s in namespace %s for only %d of its %d match entries: the others can't be combined with the configured source labels and headers.",
		skipped.Route, state.Name, state.Namespace, skipped.Matches-skipped.SkippedMatches, skipped.Matches)
}

func stopVirtualServiceFault(ctx context.Context, state *ActionState) error {
	err := extclient.Istio.RemoveAllFaults(ctx, state.Namespace, state.Name, state.FaultyRoutePrefix)
	if err != nil {
		return extension_kit.ToError(fmt.Sprintf("Failed to remove HTTP faults from VirtualService %s in namespace %s through Kubernetes API", state.Name, state.Namespace), err)
	}
	return nil
}
