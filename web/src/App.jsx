import { statusOf } from "./state.js";
import { useEvents } from "./useEvents.js";

function Timeline({ proc, rows }) {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.split);
  // Show a window around the split, not thousands of rows.
  const from = Math.max(at - 3, 0);
  return (
    <section>
      <h2>Where <code>{proc || "the command"}</code> splits</h2>
      <div className="row head">
        <span>Works</span>
        <span>Fails</span>
      </div>
      {rows.slice(from, from + 8).map((r, i) => (
        <div key={from + i} className={r.split ? "row split" : "row"}>
          <span className="good">{r.good}</span>
          <span className="bad">{r.bad}</span>
        </div>
      ))}
      {at < 0 && <p className="note">The traces look the same. Experiments will have to find it.</p>}
    </section>
  );
}

function Suspects({ state }) {
  return (
    <section>
      <h2>
        {state.done ? "Cause" : "Suspects"}: {state.live.length} of {state.suspects.length}
      </h2>
      <p className="note">{state.tried} sets tried</p>
      <ul className="suspects">
        {state.suspects.map((label, i) => (
          <li key={label} className={statusOf(state, i)}>
            {label}
          </li>
        ))}
      </ul>
    </section>
  );
}

export default function App() {
  const state = useEvents();
  return (
    <main>
      <h1>Split</h1>
      {state.error && <p className="banner fail" role="alert">{state.error}</p>}
      {state.done && (
        <p className={state.done.verdict === "PROVEN" ? "banner pass" : "banner fail"} role="status">
          {state.done.verdict}: passed {state.done.ok} of {state.done.of}
        </p>
      )}
      <Timeline proc={state.proc} rows={state.rows} />
      {state.suspects.length > 0 && <Suspects state={state} />}
    </main>
  );
}
