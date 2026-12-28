import { useEffect, useReducer } from "react";
import { initial, reduce } from "./state.js";

// Live from the server, or replayed from a saved file with ?replay=name,
// which needs no server and so works on static hosting.
export function useEvents() {
  const [state, dispatch] = useReducer(reduce, initial);
  useEffect(() => {
    dispatch({ type: "reset" });
    const replay = new URLSearchParams(location.search).get("replay");
    if (!replay) {
      const source = new EventSource("api/events");
      source.onmessage = (m) => {
        const event = JSON.parse(m.data);
        dispatch(event);
        if (event.type === "done" || event.type === "error") source.close();
      };
      return () => source.close();
    }
    let timer;
    let stopped = false;
    const name = replay.replace(/[^a-z0-9-]/gi, ""); // no paths or URLs
    fetch(`./${name}.jsonl`)
      .then((res) => (res.ok ? res.text() : Promise.reject(new Error("replay not found"))))
      .then((text) => {
        const events = text.trim().split("\n").map((line) => JSON.parse(line));
        const step = (i) => {
          if (stopped || i >= events.length) return;
          dispatch(events[i]);
          timer = setTimeout(step, 120, i + 1);
        };
        step(0);
      })
      .catch((err) => dispatch({ type: "error", message: err.message }));
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, []);
  return state;
}
