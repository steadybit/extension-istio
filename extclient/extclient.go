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
	"sort"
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

func (c *IstioClient) AddHTTPFault(ctx context.Context,
	namespace string,
	name string,
	faultyRouteNamePrefix string,
	fault *apinetv1.HTTPFaultInjection, sourceLabels map[string]string, headers map[string]*apinetv1.StringMatch) error {

	vs, err := c.clientset.NetworkingV1().VirtualServices(namespace).Get(ctx, name, v1.GetOptions{})
	if err != nil {
		return err
	}

	if len(vs.Spec.Http) == 0 {
		return fmt.Errorf("the VirtualService %s in namespace %s has no HTTP routes, so no fault can be injected", name, namespace)
	}

	vs = vs.DeepCopy()
	originalRoutes := vs.Spec.Http
	httpRoutes := make([]*apinetv1.HTTPRoute, 0, len(originalRoutes)*2)
	for i, httpRouteWithoutFault := range originalRoutes {
		httpRouteWithFault := httpRouteWithoutFault.DeepCopy()
		httpRouteWithFault.Name = fmt.Sprintf("%s_%d", faultyRouteNamePrefix, i)
		if addFault(httpRouteWithFault, fault, sourceLabels, headers) {
			httpRoutes = append(httpRoutes, httpRouteWithFault)
		}
		httpRoutes = append(httpRoutes, httpRouteWithoutFault)
	}
	if len(httpRoutes) == len(originalRoutes) {
		return fmt.Errorf("every HTTP route of the VirtualService %s in namespace %s only matches sources whose labels differ from %s, so no fault can be injected", name, namespace, formatLabels(sourceLabels))
	}
	vs.Spec.Http = httpRoutes

	_, err = c.clientset.NetworkingV1().VirtualServices(namespace).Update(ctx, vs, v1.UpdateOptions{})
	return err
}

// addFault adds the fault to the route, restricted to the given source labels and headers. A match entry that already
// requires another value for one of the source labels can never match a request from the configured sources, so it is
// dropped from the route with the fault: the fault must not reach other sources (CF-1061). addFault returns false if
// no match entry is left; the route must then get no fault at all, as a route without match entries matches every
// request.
func addFault(httpRoute *apinetv1.HTTPRoute, fault *apinetv1.HTTPFaultInjection, sourceLabels map[string]string, headers map[string]*apinetv1.StringMatch) bool {
	httpRoute.Fault = fault.DeepCopy()

	if len(sourceLabels) == 0 && len(headers) == 0 {
		return true
	}

	if len(httpRoute.Match) == 0 {
		httpRoute.Match = []*apinetv1.HTTPMatchRequest{{}}
	}

	matches := make([]*apinetv1.HTTPMatchRequest, 0, len(httpRoute.Match))
	for _, matchRequest := range httpRoute.Match {
		if conflictsWithSourceLabels(matchRequest, sourceLabels) {
			continue
		}
		if len(headers) > 0 {
			if matchRequest.Headers == nil {
				matchRequest.Headers = make(map[string]*apinetv1.StringMatch, len(headers))
			}
			for key, value := range headers {
				matchRequest.Headers[key] = value.DeepCopy()
			}
		}
		if len(sourceLabels) > 0 {
			if matchRequest.SourceLabels == nil {
				matchRequest.SourceLabels = make(map[string]string, len(sourceLabels))
			}
			maps.Copy(matchRequest.SourceLabels, sourceLabels)
		}
		matches = append(matches, matchRequest)
	}
	httpRoute.Match = matches
	return len(matches) > 0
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

func formatLabels(labels map[string]string) string {
	pairs := make([]string, 0, len(labels))
	for key, value := range labels {
		pairs = append(pairs, key+"="+value)
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ", ")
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
