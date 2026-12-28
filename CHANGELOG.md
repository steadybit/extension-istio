# Changelog

## Unreleased

- feat(chart): optional NetworkPolicy that only admits the Steadybit agent to the extension port (`networkPolicy.create` or `global.networkPolicy.create`, off by default)

## v1.0.45

### Dependency updates

- Go 1.26.0 → 1.27.0
- github.com/emicklei/go-restful/v3 v3.13.0 (removed)
- github.com/fxamacker/cbor/v2 v2.9.2 → v2.9.4
- github.com/go-openapi/jsonpointer v1.0.1 → v1.0.2
- github.com/go-openapi/jsonreference v1.0.1 → v1.0.2
- github.com/go-openapi/swag/* v0.29.2 (removed) (8 modules)
- github.com/json-iterator/go v1.1.12 (removed)
- github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd (removed)
- github.com/modern-go/reflect2 v1.0.3-0.20250322232337-35a7c28c31ee (removed)
- github.com/steadybit/action-kit/go/action_kit_test v1.4.17 → v1.4.19
- golang.org/x/oauth2 v0.36.0 → v0.37.0
- golang.org/x/time v0.15.0 → v0.16.0
- istio.io/api v1.32.1 → v1.32.2
- istio.io/client-go v1.32.1 → v1.32.2
- k8s.io/api v0.37.4 → v0.38.0
- k8s.io/apimachinery v0.37.4 → v0.38.0
- k8s.io/client-go v0.37.4 → v0.38.0
- k8s.io/kube-openapi v0.0.0-20260721132016-d427ff9ee9ad → v0.0.0-20261014044854-ca3452a79603
- k8s.io/streaming v0.37.4 → v0.38.0
- sigs.k8s.io/structured-merge-diff/v6 v6.4.2 (removed)
- sigs.k8s.io/structured-merge-diff/v7 v7.0.1 (added)

## v1.0.44

- fix: "HTTP abort", "HTTP delay" and "gRPC abort" restricted to source labels only reach requests from those sources, also on routes that already match other values of these labels
- fix: "HTTP abort", "HTTP delay" and "gRPC abort" restricted to HTTP headers no longer send requests to a route that requires another value of such a header
- feat: "HTTP abort", "HTTP delay" and "gRPC abort" warn about every HTTP route that gets no fault, or only for part of what it matches, because it can't be combined with the configured source labels and headers

### Dependency updates

- github.com/steadybit/discovery-kit/go/discovery_kit_api v1.8.0 → v1.9.0
- golang.org/x/net v0.63.0 → v0.64.0
- k8s.io/api v0.37.3 → v0.37.4
- k8s.io/apimachinery v0.37.3 → v0.37.4
- k8s.io/client-go v0.37.3 → v0.37.4
- k8s.io/streaming v0.37.3 → v0.37.4

## v1.0.43

- fix: "HTTP abort", "HTTP delay" and "gRPC abort" fail with an error on a virtual service without HTTP routes, instead of succeeding without injecting a fault
- fix: prefill query labels name what the query is filled with, without a leading "By" (e.g. "Prefill query with: Virtual service name")
- fix: wording of the "Failed to prepare attack" error
- fix: sentence case for all user-visible labels, following the [wording guide](https://github.com/steadybit/extension-kit/blob/main/docs/wording.md)

### Dependency updates

- alpine 3.24 → 3.25
- github.com/cenkalti/backoff/v7 v7.0.3 (added)
- github.com/ebitengine/purego v0.11.2 (added)
- github.com/elastic/go-sysinfo v1.15.5 → v1.16.0
- github.com/getkin/kin-openapi v0.153.0 → v0.154.0
- github.com/grpc-ecosystem/grpc-gateway/v2 v2.31.0 → v2.34.0
- github.com/steadybit/action-kit/go/action_kit_sdk v1.4.3 → v1.4.4
- github.com/steadybit/discovery-kit/go/discovery_kit_sdk v1.6.0 → v1.6.1
- github.com/steadybit/extension-kit v1.13.2 → v1.13.4
- go.opentelemetry.io/auto/sdk v1.2.1 → v1.2.2
- go.opentelemetry.io/otel/* v1.47.0 → v1.48.0 (7 modules)
- go.yaml.in/yaml/v3 v3.0.5 → v3.0.6
- golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba → v0.0.0-20261113113407-e3970619a1a4
- golang.org/x/net v0.62.0 → v0.63.0
- golang.org/x/term v0.47.0 → v0.48.0
- google.golang.org/genproto/* v0.0.0-20260928230214-8a89bd6388cc → v0.0.0-20261202194610-22e8acf14972 (2 modules)
- google.golang.org/grpc v1.84.0 → v1.85.0
- istio.io/api v1.32.0 → v1.32.1
- istio.io/client-go v1.32.0 → v1.32.1

## v1.0.42

- chore(deps): bump extension-kit to v1.13.1 and discovery-kit SDK to v1.5.1
- chore(deps): bump k8s.io/apimachinery from 0.37.2 to 0.37.3
- chore(deps): bump k8s.io/client-go from 0.37.2 to 0.37.3
- chore(deps): update action_kit_sdk to v1.4.3 and discovery_kit_sdk to v1.5.2
- chore(deps): update discovery_kit_sdk to v1.5.3
- chore(deps): update discovery_kit_sdk to v1.6.0
- chore: stop passing the unused token to ghcr-cleanup (#360)
- fix: targets no longer disappear while the extension runs its first discovery after a restart. Until that discovery has finished, the extension tells the agent that it is not ready yet instead of reporting no targets, and the agent keeps the targets it already had. Needs [agent 2.5.1](https://changelog.steadybit.com/#agent-2.5.1) or later.

## v1.0.41

- chore(deps): bump github.com/KimMachineGun/automemlimit
- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump the steadybit group with 2 updates
- chore: remove invalid artifacthub.io/images annotation
- ci: CLA check with a GitHub App token (#352)
- ci: restart test environments without the deployer token (#357)
- ci: stop passing unused secrets to the shared workflow (#356)

## v1.0.40

- chore(deps): bump github.com/steadybit/discovery-kit/go/discovery_kit_sdk
- chore(deps): bump istio.io/api from 1.32.0-rc.2 to 1.32.0
- chore(deps): bump istio.io/client-go from 1.31.4 to 1.32.0

## v1.0.39

- chore(deps): bump golang.org/x/net to v0.62.0
- chore(deps): bump istio.io/api from 1.32.0-beta.0 to 1.32.0-rc.1
- chore(deps): bump istio.io/api from 1.32.0-rc.1 to 1.32.0-rc.2
- chore(deps): bump istio.io/client-go from 1.31.3 to 1.31.4
- chore(deps): bump k8s.io/apimachinery from 0.37.1 to 0.37.2
- chore(deps): bump k8s.io/client-go from 0.37.1 to 0.37.2
- feat: HTTP Abort, HTTP Delay and gRPC Abort show their request filters (headers, header match type, source labels) in a "Traffic Filter" group on platforms that support parameter groups
- feat: show the request filters of the Istio attacks in a Traffic Filter group

## v1.0.38

- chore(deps): bump github.com/KimMachineGun/automemlimit
- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump istio.io/api
- chore(deps): bump istio.io/client-go from 1.31.2 to 1.31.3

## v1.0.37

- chore(deps): bump istio.io/api from 1.31.1 to 1.31.2
- chore(deps): bump istio.io/client-go from 1.31.1 to 1.31.2

## v1.0.36

- chore(deps): bump golang.org/x/net to v0.61.0

## v1.0.35

- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump istio.io/api from 1.31.0 to 1.31.1
- chore(deps): bump istio.io/client-go from 1.31.0 to 1.31.1
- chore(deps): bump k8s.io/client-go from 0.37.0 to 0.37.1

## v1.0.34

- Add OpenTelemetry tracing support
- Refuse to start when a required parameter is set but empty
- Update dependencies

## v1.0.33

- chore(deps): bump github.com/KimMachineGun/automemlimit from 0.7.5 to 1.0.0
- chore(deps): bump k8s.io/client-go from 0.36.4 to 0.37.0

## v1.0.32

- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump istio.io/api from 1.30.3 to 1.31.0
- chore(deps): bump istio.io/client-go from 1.30.3 to 1.31.0

## v1.0.31

- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump github.com/steadybit/discovery-kit/go/discovery_kit_test
- chore(deps): bump github.com/stretchr/testify from 1.12.0 to 1.12.1
- chore(deps): bump golang from 1.26-alpine to 1.27-alpine
- chore(deps): bump k8s.io/client-go from 0.36.3 to 0.36.4

## v1.0.30

- chore(deps): bump github.com/stretchr/testify from 1.11.1 to 1.12.0
- chore(deps): bump steadybit kits and drop Go patch pin (#315)

## v1.0.29

- feat: support filtering targets out of discovery

## v1.0.28

- chore(deps): update dependencies

## v1.0.27

- chore(deps): bump istio.io/api
- chore(deps): bump istio.io/client-go from 1.30.2 to 1.30.3

## v1.0.26

- ci: skip build on .trivyignore.yml-only changes [skip ci]

## v1.0.25

- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_sdk
- chore(deps): bump github.com/steadybit/discovery-kit/go/discovery_kit_sdk
- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump go to 1.26.5 (#311)
- chore(deps): bump istio.io/api from 1.30.1 to 1.30.2
- chore(deps): bump istio.io/client-go from 1.30.1 to 1.30.2
- chore: add Claude Code workflows (#305)
- chore: silence SonarQube finding on secrets: inherit in Claude workflows
- refactor: register extension index via exthttp.RegisterRevisionedHandler (#312)

## v1.0.24

- chore(deps): bump alpine from 3.23 to 3.24
- chore(deps): bump golang.org/x/net to v0.55.0 (CVE-2026-39821) (#298)
- chore(deps): bump k8s.io/client-go from 0.36.1 to 0.36.2

## v1.0.23

- chore(deps): bump istio.io/api from 1.30.0 to 1.30.1
- chore(deps): bump istio.io/client-go from 1.30.0 to 1.30.1
- chore: update to go 1.26.4
- feat: add weekly auto patch-release workflow

## v1.0.22

- Support discovery group attribute via `STEADYBIT_EXTENSION_DISCOVERY_GROUP` env var (or `discovery.group` Helm value) — when set, the extension adds `steadybit.group=<value>` to every discovered target
- Update dependencies

## v1.0.21

- Bump Go to 1.26.3
- Update dependencies

## v1.0.20

- Bump Go to 1.25.9
- Support if-none-match for the extension list endpoint
- Update dependencies

## v1.0.19

- feat(chart): split image.name into image.registry + image.name
- Support global.priorityClassName
- Update alpine packages in Docker image to address CVEs
- Update dependencies

## v1.0.18

- Update dependencies

## v1.0.17

- Update dependencies

## v1.0.16

- Update dependencies

## v1.0.15

- Updated dependencies

## v1.0.14

- update dependencies
- Fix: only create faulty route if the sourceLabel is the same as the original route, discard if sourceLabel value is different to not unintentionally create a new faulty route with unwanted destination

## v1.0.13

- update dependencies
- Use uid instead of name for user statement in Dockerfile

## v1.0.12

- Set new `Technology` property in extension description
- Update dependencies (go 1.23)

## v1.0.11

- Update dependencies (go 1.22)

## v1.0.10

- Update dependencies

## v1.0.9

- Update dependencies

## v1.0.8

- Update dependencies

## v1.0.7

- Update dependencies

## v1.0.6

- Added `pprof` endpoints for debugging purposes
- Update dependencies

## v1.0.5

- Possibility to exclude attributes from discovery

## v1.0.4

- update dependencies
-
## v1.0.3

- migration to new unified steadybit actionIds and targetTypes

## v1.0.2

- update dependencies

## v1.0.1

- update dependencies

## v1.0.1

- deps updates
- helm chart updates

## v1.0.0

 - Initial release
