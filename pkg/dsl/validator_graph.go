package dsl

import "regexp"

var exprPattern = regexp.MustCompile(`^\$\{[^}]+\}$`)

// buildAdjacency constructs successor edges for control-flow analysis.
func buildAdjacency(wf *WorkflowDefinition) map[string][]string {
	adj := make(map[string][]string)
	addEdge := func(from, to string) {
		if from == "" || to == "" {
			return
		}
		adj[from] = appendUnique(adj[from], to)
	}

	var walk func(steps []Step, exitTarget string)
	walk = func(steps []Step, exitTarget string) {
		for i, step := range steps {
			var sequentialNext string
			if step.Next != "" {
				sequentialNext = step.Next
			} else if i+1 < len(steps) {
				sequentialNext = steps[i+1].ID
			} else {
				sequentialNext = exitTarget
			}

			switch step.Type {
			case "choice":
				for _, choice := range step.Choices {
					addEdge(step.ID, choice.Next)
				}
				if sequentialNext != "" && len(step.Choices) == 0 {
					addEdge(step.ID, sequentialNext)
				}
			case "parallel":
				branchExits := make([]string, 0, len(step.Branches))
				for _, branch := range step.Branches {
					if len(branch.Steps) > 0 {
						addEdge(step.ID, branch.Steps[0].ID)
						walk(branch.Steps, sequentialNext)
						last := branch.Steps[len(branch.Steps)-1]
						exit := resolveStepExit(last, branch.Steps)
						if exit == "" {
							exit = sequentialNext
						}
						branchExits = append(branchExits, exit)
					}
				}
				for _, exit := range branchExits {
					if exit != "" && sequentialNext != "" && exit != sequentialNext {
						addEdge(exit, sequentialNext)
					}
				}
			default:
				if step.OnError != nil {
					for _, c := range step.OnError.Catch {
						addEdge(step.ID, c.Next)
					}
				}
				addEdge(step.ID, sequentialNext)
			}
		}
	}

	walk(wf.Spec.Steps, "")
	return adj
}

func resolveStepExit(step Step, siblings []Step) string {
	if step.Next != "" {
		return step.Next
	}
	for i, s := range siblings {
		if s.ID == step.ID && i+1 < len(siblings) {
			return siblings[i+1].ID
		}
	}
	return ""
}

func entryNodes(wf *WorkflowDefinition) []string {
	if len(wf.Spec.Steps) == 0 {
		return nil
	}
	return []string{wf.Spec.Steps[0].ID}
}

func reachableFromEntries(adj map[string][]string, entries []string) map[string]struct{} {
	reachable := make(map[string]struct{})
	var visit func(id string)
	visit = func(id string) {
		if _, seen := reachable[id]; seen {
			return
		}
		reachable[id] = struct{}{}
		for _, next := range adj[id] {
			visit(next)
		}
	}
	for _, e := range entries {
		visit(e)
	}
	return reachable
}

func hasCycle(adj map[string][]string) bool {
	visited := make(map[string]bool)
	stack := make(map[string]bool)

	var dfs func(node string) bool
	dfs = func(node string) bool {
		if stack[node] {
			return true
		}
		if visited[node] {
			return false
		}
		visited[node] = true
		stack[node] = true
		for _, next := range adj[node] {
			if dfs(next) {
				return true
			}
		}
		stack[node] = false
		return false
	}

	for node := range adj {
		if dfs(node) {
			return true
		}
	}
	return false
}

func appendUnique(slice []string, value string) []string {
	for _, v := range slice {
		if v == value {
			return slice
		}
	}
	return append(slice, value)
}
