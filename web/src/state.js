// All interface logic is this pure function, so it is easy to test.
export const initial = {
  proc: "",
  rows: [],
  suspects: [],
  live: [], // smallest set seen to pass so far
  cause: [],
  tried: 0,
  done: null,
  error: "",
};

export function reduce(state, e) {
  switch (e.type) {
    case "reset":
      return initial;
    case "timeline":
      return { ...state, proc: e.proc ?? "", rows: e.rows ?? [] };
    case "start":
      return { ...state, suspects: e.suspects ?? [], live: (e.suspects ?? []).map((_, i) => i) };
    case "trial": {
      const smaller = e.passed && e.set.length < state.live.length;
      return { ...state, tried: state.tried + 1, live: smaller ? e.set : state.live };
    }
    case "done": {
      const cause = e.set ?? [];
      return { ...state, cause, live: cause, done: { verdict: e.verdict, ok: e.ok ?? 0, of: e.of } };
    }
    case "error":
      return { ...state, error: e.message };
    default:
      return state;
  }
}

export function statusOf(state, i) {
  if (state.cause.includes(i)) return "cause";
  return state.live.includes(i) ? "live" : "out";
}
