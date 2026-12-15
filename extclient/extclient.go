// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extclient

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/rs/zerolog/log"
	"golang.org/x/exp/slices"
	apinetv1 "istio.io/api/networking/v1"
	networkingv1 "istio.io/client-go/pkg/apis/networking/v1"
	versionedClient "istio.io/client-go/pkg/clientset/versioned"
	informers "istio.io/client-go/pkg/informers/externalversions"
	v1lister "istio.io/client-go/pkg/listers/networking/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
	"maps"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var Istio *IstioClient

type IstioClient struct {
	clientset               versionedClient.Interface
	virtualServicesLister   v1lister.VirtualServiceLister
	virtualServicesInformer cache.SharedIndexInformer
	gatewaysLister          v1lister.GatewayLister
	gatewaysInformer        cache.SharedIndexInformer
}

func (c *IstioClient) GetVirtualServices() []*networkingv1.VirtualService {
	vs, err := c.virtualServicesLister.List(labels.Everything())

	if err != nil {
		log.Error().Err(err).Msgf("Failed fetching VirtualService resources")
		return []*networkingv1.VirtualService{}
	}

	return vs
}

func (c *IstioClient) GetGateways() []*networkingv1.Gateway {
	gw, err := c.gatewaysLister.List(labels.Everything())

	if err != nil {
		log.Error().Err(err).Msgf("Failed fetching VirtualService resources")
		return []*networkingv1.Gateway{}
	}

	return gw
}

// SkippedRoute is an HTTP route whose match entries could not all be combined with the configured source labels and
// headers, so the fault reaches less of the route's traffic than the route matches.
type SkippedRoute struct {
	// Route is the quoted name of the route, or its position (#1 is the first route) if it has no name.
	Route string
	// SkippedMatches is the number of match entries of the route that get no fault.
	SkippedMatches int
	// Matches is the number of match entries of the route.
	Matches int
}

// WithoutFault reports whether the route got no fault at all.
func (s SkippedRoute) WithoutFault() bool {
	return s.SkippedMatches == s.Matches
}

// AddHTTPFault adds the fault to the HTTP routes of the VirtualService, restricted to the given source labels and
// headers. It returns the routes that the fault could not be injected into, in whole or in part, and fails if that is
// every route.
func (c *IstioClient) AddHTTPFault(ctx context.Context,
	namespace string,
	name string,
	faultyRouteNamePrefix string,
	fault *apinetv1.HTTPFaultInjection, sourceLabels map[string]string, headers map[string]*apinetv1.StringMatch) ([]SkippedRoute, error) {

	vs, err := c.clientset.NetworkingV1().VirtualServices(namespace).Get(ctx, name, v1.GetOptions{})
	if err != nil {
		return nil, err
	}

	if len(vs.Spec.Http) == 0 {
		return nil, fmt.Errorf("the VirtualService %s in namespace %s has no HTTP routes, so no fault can be injected", name, namespace)
	}

	vs = vs.DeepCopy()
	originalRoutes := vs.Spec.Http
	httpRoutes := make([]*apinetv1.HTTPRoute, 0, len(originalRoutes)*2)
	var skipped []SkippedRoute
	for i, httpRouteWithoutFault := range originalRoutes {
		httpRouteWithFault := httpRouteWithoutFault.DeepCopy()
		httpRouteWithFault.Name = fmt.Sprintf("%s_%d", faultyRouteNamePrefix, i)
		skippedMatches := addFault(httpRouteWithFault, fault, sourceLabels, headers)
		if skippedMatches > 0 {
			skipped = append(skipped, SkippedRoute{
				Route:          routeLabel(httpRouteWithoutFault, i),
				SkippedMatches: skippedMatches,
				Matches:        skippedMatches + len(httpRouteWithFault.Match),
			})
		}
		// A route without match entries matches every request, so a route that lost all of them must get no fault.
		if skippedMatches == 0 || len(httpRouteWithFault.Match) > 0 {
			httpRoutes = append(httpRoutes, httpRouteWithFault)
		}
		httpRoutes = append(httpRoutes, httpRouteWithoutFault)
	}
	if len(httpRoutes) == len(originalRoutes) {
		return nil, fmt.Errorf("no HTTP route of the VirtualService %s in namespace %s can be combined with the configured source labels and headers, so no fault can be injected", name, namespace)
	}
	vs.Spec.Http = httpRoutes

	_, err = c.clientset.NetworkingV1().VirtualServices(namespace).Update(ctx, vs, v1.UpdateOptions{})
	if err != nil {
		return nil, err
	}
	return skipped, nil
}

func routeLabel(httpRoute *apinetv1.HTTPRoute, index int) string {
	if httpRoute.Name == "" {
		return fmt.Sprintf("#%d", index+1)
	}
	return fmt.Sprintf("%q", httpRoute.Name)
}

// addFault adds the fault to the route, restricted to the given source labels and headers. A match entry that can't
// be combined with them is dropped from the route with the fault (CF-1061): overwriting what the entry requires would
// send requests to this route that it never matched, and keeping the entry as it is would let the fault reach
// requests nobody selected. addFault returns the number of dropped match entries.
func addFault(httpRoute *apinetv1.HTTPRoute, fault *apinetv1.HTTPFaultInjection, sourceLabels map[string]string, headers map[string]*apinetv1.StringMatch) int {
	httpRoute.Fault = fault.DeepCopy()

	if len(sourceLabels) == 0 && len(headers) == 0 {
		return 0
	}

	if len(httpRoute.Match) == 0 {
		httpRoute.Match = []*apinetv1.HTTPMatchRequest{{}}
	}

	matches := make([]*apinetv1.HTTPMatchRequest, 0, len(httpRoute.Match))
	for _, matchRequest := range httpRoute.Match {
		if restrictMatch(matchRequest, sourceLabels, headers) {
			matches = append(matches, matchRequest)
		}
	}
	skipped := len(httpRoute.Match) - len(matches)
	httpRoute.Match = matches
	return skipped
}

// restrictMatch narrows the match entry to the given source labels and headers. It returns false, leaving the entry
// as it is, if the entry can't be combined with them.
func restrictMatch(matchRequest *apinetv1.HTTPMatchRequest, sourceLabels map[string]string, headers map[string]*apinetv1.StringMatch) bool {
	if conflictsWithSourceLabels(matchRequest, sourceLabels) {
		return false
	}
	narrowedHeaders := make(map[string]*apinetv1.StringMatch, len(headers))
	for configuredKey, configured := range headers {
		if withoutKey, ok := headerKey(matchRequest.WithoutHeaders, configuredKey); ok && excludesAll(matchRequest.WithoutHeaders[withoutKey], configured) {
			return false
		}
		// Header names are case-insensitive, so the entry may spell the header differently. Its spelling is kept:
		// two spellings of one header in an entry would be two requirements for the same header.
		key, _ := headerKey(matchRequest.Headers, configuredKey)
		narrowed, ok := narrowHeaderMatch(matchRequest.Headers[key], configured)
		if !ok {
			return false
		}
		narrowedHeaders[key] = narrowed
	}

	if len(narrowedHeaders) > 0 {
		if matchRequest.Headers == nil {
			matchRequest.Headers = make(map[string]*apinetv1.StringMatch, len(narrowedHeaders))
		}
		maps.Copy(matchRequest.Headers, narrowedHeaders)
	}
	if len(sourceLabels) > 0 {
		if matchRequest.SourceLabels == nil {
			matchRequest.SourceLabels = make(map[string]string, len(sourceLabels))
		}
		maps.Copy(matchRequest.SourceLabels, sourceLabels)
	}
	return true
}

// conflictsWithSourceLabels reports whether the match entry requires another value for one of the source labels.
func conflictsWithSourceLabels(matchRequest *apinetv1.HTTPMatchRequest, sourceLabels map[string]string) bool {
	for key, value := range sourceLabels {
		if existing, ok := matchRequest.SourceLabels[key]; ok && existing != value {
			return true
		}
	}
	return false
}

// headerKey returns the key under which the header is in the map, whatever its case, and whether it is in the map. It
// returns the given name if it is not.
func headerKey(headers map[string]*apinetv1.StringMatch, name string) (string, bool) {
	if _, ok := headers[name]; ok {
		return name, true
	}
	for key := range headers {
		if strings.EqualFold(key, name) {
			return key, true
		}
	}
	return name, false
}

// isAnyValue reports whether the match accepts every value of a header, so that it only requires the header to be
// present. Istio reads a match without a type, an empty prefix and the regular expressions "*" and ".*" that way.
func isAnyValue(match *apinetv1.StringMatch) bool {
	switch m := match.GetMatchType().(type) {
	case nil:
		return true
	case *apinetv1.StringMatch_Prefix:
		return m.Prefix == ""
	case *apinetv1.StringMatch_Regex:
		return m.Regex == "*" || m.Regex == ".*"
	}
	return false
}

// excludesAll reports whether a withoutHeaders match of an entry rules out every value that the configured match
// accepts, so that no request could match both. It returns false if it can't tell.
func excludesAll(without, configured *apinetv1.StringMatch) bool {
	if isAnyValue(without) {
		return true
	}
	switch c := configured.GetMatchType().(type) {
	case *apinetv1.StringMatch_Exact:
		return acceptsValue(without, c.Exact)
	case *apinetv1.StringMatch_Prefix:
		return without.GetPrefix() != "" && strings.HasPrefix(c.Prefix, without.GetPrefix())
	case *apinetv1.StringMatch_Regex:
		w, ok := without.GetMatchType().(*apinetv1.StringMatch_Regex)
		return ok && w.Regex == c.Regex
	}
	return false
}

// narrowHeaderMatch returns the match for a header that only accepts the values that both the match entry of the
// route (existing) and the attack (configured) accept. It returns false if there is no such value, or if it can't be
// expressed as one match, which is the case for most combinations with a regular expression.
func narrowHeaderMatch(existing, configured *apinetv1.StringMatch) (*apinetv1.StringMatch, bool) {
	if isAnyValue(existing) {
		return configured.DeepCopy(), true
	}
	if isAnyValue(configured) {
		return existing, true
	}

	switch e := existing.GetMatchType().(type) {
	case *apinetv1.StringMatch_Exact:
		if acceptsValue(configured, e.Exact) {
			return existing, true
		}
	case *apinetv1.StringMatch_Prefix:
		return narrowPrefixMatch(existing, e.Prefix, configured)
	case *apinetv1.StringMatch_Regex:
		return narrowRegexMatch(existing, e.Regex, configured)
	}
	return nil, false
}

// narrowPrefixMatch is narrowHeaderMatch for a match entry that requires the given prefix.
func narrowPrefixMatch(existing *apinetv1.StringMatch, prefix string, configured *apinetv1.StringMatch) (*apinetv1.StringMatch, bool) {
	switch c := configured.GetMatchType().(type) {
	case *apinetv1.StringMatch_Exact:
		if strings.HasPrefix(c.Exact, prefix) {
			return configured.DeepCopy(), true
		}
	case *apinetv1.StringMatch_Prefix:
		if strings.HasPrefix(c.Prefix, prefix) {
			return configured.DeepCopy(), true
		}
		if strings.HasPrefix(prefix, c.Prefix) {
			return existing, true
		}
	}
	return nil, false
}

// narrowRegexMatch is narrowHeaderMatch for a match entry that requires the given regular expression.
func narrowRegexMatch(existing *apinetv1.StringMatch, regex string, configured *apinetv1.StringMatch) (*apinetv1.StringMatch, bool) {
	switch c := configured.GetMatchType().(type) {
	case *apinetv1.StringMatch_Exact:
		if acceptsValue(existing, c.Exact) {
			return configured.DeepCopy(), true
		}
	case *apinetv1.StringMatch_Regex:
		if c.Regex == regex {
			return existing, true
		}
	}
	return nil, false
}

// acceptsValue reports whether the match accepts the value. Like Istio, it matches a regular expression against the
// whole value.
func acceptsValue(match *apinetv1.StringMatch, value string) bool {
	switch m := match.GetMatchType().(type) {
	case *apinetv1.StringMatch_Exact:
		return m.Exact == value
	case *apinetv1.StringMatch_Prefix:
		return strings.HasPrefix(value, m.Prefix)
	case *apinetv1.StringMatch_Regex:
		re, err := regexp.Compile("^(?:" + m.Regex + ")$")
		return err == nil && re.MatchString(value)
	}
	return false
}

func (c *IstioClient) RemoveAllFaults(ctx context.Context, namespace string, name string, faultyRouteNamePrefix string) error {
	vs, err := c.clientset.NetworkingV1().VirtualServices(namespace).Get(ctx, name, v1.GetOptions{})
	if err != nil {
		return err
	}

	if len(vs.Spec.Http) == 0 {
		return nil
	}

	vs = vs.DeepCopy()
	for i := len(vs.Spec.Http) - 1; i >= 0; i-- {
		httpRoute := vs.Spec.Http[i]
		if strings.HasPrefix(httpRoute.Name, faultyRouteNamePrefix) {
			vs.Spec.Http = slices.Delete(vs.Spec.Http, i, i+1)
		}
	}

	_, err = c.clientset.NetworkingV1().VirtualServices(namespace).Update(ctx, vs, v1.UpdateOptions{})
	return err
}

func NewIstioClient(clientset versionedClient.Interface, stopCh <-chan struct{}) *IstioClient {
	factory := informers.NewSharedInformerFactory(clientset, 0)

	virtualServices := factory.Networking().V1().VirtualServices()
	virtualServicesInformer := virtualServices.Informer()

	go factory.Start(stopCh)

	log.Info().Msgf("Start Kubernetes cache sync.")
	if !cache.WaitForCacheSync(stopCh,
		virtualServicesInformer.HasSynced,
	) {
		log.Fatal().Msg("Timed out waiting for caches to sync")
	}
	log.Info().Msgf("Caches synced.")

	return &IstioClient{
		clientset:               clientset,
		virtualServicesLister:   virtualServices.Lister(),
		virtualServicesInformer: virtualServicesInformer,
	}
}

func PrepareClient(stopCh <-chan struct{}) {
	clientset := createIstioClientset()
	Istio = NewIstioClient(clientset, stopCh)
}

func createIstioClientset() versionedClient.Interface {
	config, err := rest.InClusterConfig()
	if err == nil {
		log.Info().Msgf("Extension is running inside a cluster, config found")
	} else if errors.Is(err, rest.ErrNotInCluster) {
		log.Info().Msgf("Extension is not running inside a cluster, try local .kube config")
		var kubeconfig *string
		if home := homedir.HomeDir(); home != "" {
			kubeconfig = flag.String("kubeconfig", filepath.Join(home, ".kube", "config"), "(optional) absolute path to the kubeconfig file")
		} else {
			kubeconfig = flag.String("kubeconfig", "", "absolute path to the kubeconfig file")
		}
		flag.Parse()
		// use the current context in kubeconfig
		config, err = clientcmd.BuildConfigFromFlags("", *kubeconfig)
	}

	if err != nil {
		log.Fatal().Err(err).Msgf("Could not find kubernetes config")
	}

	config.UserAgent = "steadybit-extension-kubernetes"
	config.Timeout = time.Second * 10

	istioClient, err := versionedClient.NewForConfig(config)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create istio client")
	}

	info, err := istioClient.ServerVersion()
	if err != nil {
		log.Fatal().Err(err).Msgf("Could not fetch server version.")
	}

	log.Info().Msgf("Cluster connected! Kubernetes Server Version %+v", info)

	return istioClient
}
