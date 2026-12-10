// The one place the page imports the brain's typed actions and events from:
// generated from doom/backend/brain.py by `voqalize types` (never edited by hand).
export * from './actions.gen';
// `suggest` until the regenerated actions.gen.ts carries it: delete this line and actions.suggest.ts then.
export { type Suggest, type UiAction, type UiActionCommand, asUiAction } from './actions.suggest';
