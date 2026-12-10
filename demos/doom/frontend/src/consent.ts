/** The gate's consent tick: written by the call's gate line (`Call.tsx`), read by Enter. */
let agreed = false;
export const consent = {
  get: (): boolean => agreed,
  set: (v: boolean): void => {
    agreed = v;
  },
};
