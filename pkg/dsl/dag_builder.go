package dsl

// buildDAG materializes an executable DAG from a validated workflow definition.
func buildDAG(wf *WorkflowDefinition) *DAG {
	dag := &DAG{
		WorkflowName:    wf.Metadata.Name,
		WorkflowVersion: wf.Metadata.Version,
		ExecutionMode:   wf.Spec.ExecutionMode,
		Nodes:           make(map[string]*DAGNode),
		Compensation:    wf.Spec.Compensation,
	}

	var register func(steps []Step, parentParallel, branchID string)
	register = func(steps []Step, parentParallel, branchID string) {
		for _, step := range steps {
			dag.Nodes[step.ID] = &DAGNode{
				ID:    step.ID,
				Type:  step.Type,
				Step:  step,
				Scope: NodeScope{ParentParallelID: parentParallel, BranchID: branchID},
			}
			if step.Type == "activity" && step.Compensation != nil {
				dag.Nodes[step.ID].Compensation = CompensationMetaFromBlock(step.Compensation)
			}
			if step.Type == "parallel" {
				for _, branch := range step.Branches {
					register(branch.Steps, step.ID, branch.ID)
				}
			}
		}
	}
	register(wf.Spec.Steps, "", "")

	var walk func(steps []Step, exitTarget, parentParallel, branchID string)
	walk = func(steps []Step, exitTarget, parentParallel, branchID string) {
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
					linkDAG(dag, step.ID, choice.Next)
				}
			case "parallel":
				branchExits := make([]string, 0, len(step.Branches))
				for _, branch := range step.Branches {
					if len(branch.Steps) == 0 {
						continue
					}
					first := branch.Steps[0].ID
					linkDAG(dag, step.ID, first)
					walk(branch.Steps, sequentialNext, step.ID, branch.ID)
					last := branch.Steps[len(branch.Steps)-1]
					exit := resolveDAGExit(last, branch.Steps)
					if exit == "" {
						exit = sequentialNext
					}
					branchExits = append(branchExits, exit)
				}
				for _, exit := range branchExits {
					if exit != "" && sequentialNext != "" && exit != sequentialNext {
						linkDAG(dag, exit, sequentialNext)
					}
				}
			default:
				if step.OnError != nil {
					for _, c := range step.OnError.Catch {
						linkDAG(dag, step.ID, c.Next)
					}
				}
				if sequentialNext != "" {
					linkDAG(dag, step.ID, sequentialNext)
				}
			}
		}
	}

	walk(wf.Spec.Steps, "", "", "")
	if len(wf.Spec.Steps) > 0 {
		dag.EntryNodeIDs = []string{wf.Spec.Steps[0].ID}
	}
	return dag
}

func resolveDAGExit(step Step, siblings []Step) string {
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

func linkDAG(dag *DAG, from, to string) {
	if from == "" || to == "" {
		return
	}
	fromNode, ok := dag.Nodes[from]
	if !ok {
		return
	}
	for _, s := range fromNode.Successors {
		if s == to {
			return
		}
	}
	fromNode.Successors = append(fromNode.Successors, to)

	toNode, ok := dag.Nodes[to]
	if !ok {
		return
	}
	for _, d := range toNode.Dependencies {
		if d == from {
			return
		}
	}
	toNode.Dependencies = append(toNode.Dependencies, from)
}
