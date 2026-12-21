import type { Poll } from "../types";

interface Props {
  poll: Poll;
  /** Option this browser voted for, highlighted with a tick. */
  myChoice?: string | null;
}

/** Animated result bars. Widths transition smoothly as live votes arrive. */
export default function Results({ poll, myChoice }: Props) {
  const leader = Math.max(0, ...poll.options.map((o) => o.votes));
  return (
    <div className="results">
      {poll.options.map((option) => {
        const pct = poll.totalVotes > 0 ? Math.round((option.votes / poll.totalVotes) * 100) : 0;
        const isLeader = option.votes === leader && leader > 0;
        return (
          <div key={option.id} className={`result-row${isLeader ? " leader" : ""}`}>
            <div className="result-head">
              <span className="result-label">
                {option.text}
                {myChoice === option.id && <span className="your-vote">Your vote</span>}
              </span>
              <span className="result-numbers">
                <strong>{pct}%</strong>
                <span className="muted">
                  {option.votes} {option.votes === 1 ? "vote" : "votes"}
                </span>
              </span>
            </div>
            <div className="bar-track" role="img" aria-label={`${option.text}: ${pct}%`}>
              <div className="bar-fill" style={{ width: `${pct}%` }} />
            </div>
          </div>
        );
      })}
      <p className="total-votes">
        {poll.totalVotes} {poll.totalVotes === 1 ? "vote" : "votes"} so far
      </p>
    </div>
  );
}
