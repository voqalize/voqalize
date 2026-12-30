package forge

// What Ada says for an action that landed when the model's turn said nothing. By then it has
// run, so each line says that it is done, and no more than that: the studio shows the rest.

func (OpenList) landed() []string        { return []string{"Here's the list.", "Back on the list."} }
func (OpenWorkflow) landed() []string    { return []string{"It's open.", "Here it is."} }
func (CreateWorkflow) landed() []string  { return []string{"The draft's up.", "Draft created."} }
func (AddState) landed() []string        { return []string{"Step added.", "Added."} }
func (InsertGateway) landed() []string   { return []string{"The branch is in.", "Branch added."} }
func (AddBranch) landed() []string       { return []string{"Branch added.", "Added."} }
func (SetRoute) landed() []string        { return []string{"Rewired.", "Route set."} }
func (UpdateState) landed() []string     { return []string{"Updated.", "Done."} }
func (RemoveState) landed() []string     { return []string{"Removed.", "It's gone."} }
func (AddContextField) landed() []string { return []string{"Field added.", "Added."} }
func (AddField) landed() []string        { return []string{"Field added.", "Added."} }
func (SetCode) landed() []string         { return []string{"The code's in.", "Done."} }
func (AddTest) landed() []string         { return []string{"Test added.", "Added."} }
func (RunTests) landed() []string        { return []string{"The tests are running.", "Running them."} }
func (ReviewCoverage) landed() []string {
	return []string{"The gaps are on screen.", "Here are the gaps."}
}
func (ResolveGap) landed() []string      { return []string{"Gap closed.", "Closed."} }
func (RunScenario) landed() []string     { return []string{"The run is on screen.", "Here's the run."} }
func (PublishWorkflow) landed() []string { return []string{"Published. It's live."} }
func (SetPanel) landed() []string        { return []string{"Here it is.", "There."} }
func (FocusState) landed() []string      { return []string{"Right there.", "There."} }
func (ShowCode) landed() []string        { return []string{"Here's the code.", "There's the code."} }
