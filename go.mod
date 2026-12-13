module px0

go 1.25

require (
	github.com/alecthomas/chroma/v2 v2.27.0
	github.com/sathish316/agentapps_framework_v2/agent_delegation_framework/go v0.0.0
	github.com/yuin/goldmark v1.8.6
)

require github.com/dlclark/regexp2/v2 v2.2.1 // indirect

// The delegation framework (harness detection and runs, background jobs,
// multi-turn sessions) lives in the framework/ submodule: agentapps_framework_v2
// on its develop-duet branch. Run `git submodule update --init` after cloning.
replace github.com/sathish316/agentapps_framework_v2/agent_delegation_framework/go => ./framework/agent_delegation_framework/go
