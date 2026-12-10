// Stand-in for the `suggest` action until actions.gen.ts is regenerated with it. The
// explicit re-export in actions.ts shadows the generated names; delete that line and this
// file once the generated union has `suggest`.
import { asUiAction as asGeneratedUiAction, type UiAction as GeneratedUiAction } from './actions.gen';

/** Things the visitor can say right now: 0 to 3 short spoken phrases; empty hides them. */
export interface Suggest {
  phrases: string[];
}

export type UiAction = GeneratedUiAction | { command: 'suggest'; payload: Suggest };

export type UiActionCommand = UiAction['command'];

export function asUiAction(command: string, payload: unknown): UiAction | null {
  return command === 'suggest' ? { command, payload: payload as Suggest } : asGeneratedUiAction(command, payload);
}
