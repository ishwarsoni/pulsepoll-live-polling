import { useEffect, useState } from "react";
import { api, rememberVote, votedOption } from "../api";
import CopyLink from "../components/CopyLink";
import Results from "../components/Results";
import type { Poll } from "../types";

interface Props {
  slug: string;
  navigate: (path: string) => void;
}

/**
 * Public poll page (/p/:slug). Anyone with the link can vote — no account
 * needed. Results arrive over a Server-Sent Events stream backed by Redis
 * pub/sub, so the bars move the moment anyone votes, with no refresh.
 * EventSource reconnects automatically if the connection drops.
 */
export default function PollPage({ slug, navigate }: Props) {
  const [poll, setPoll] = useState<Poll | null>(null);
  const [error, setError] = useState("");
  const [myChoice, setMyChoice] = useState<string | null>(() => votedOption(slug));
  const [voting, setVoting] = useState<string | null>(null);
  const [live, setLive] = useState(false);
  const [deleted, setDeleted] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .getPoll(slug)
      .then(({ poll }) => {
        if (!cancelled) setPoll(poll);
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Could not load this poll");
        }
      });

    const source = new EventSource(api.streamUrl(slug));
    source.addEventListener("open", () => setLive(true));
    source.addEventListener("error", () => setLive(false)); // browser retries on its own
    source.addEventListener("results", (event) => {
      try {
        const data = JSON.parse((event as MessageEvent).data) as Poll & { deleted?: boolean };
        if (data.deleted) {
          setDeleted(true);
          source.close();
          return;
        }
        setPoll(data);
        setLive(true);
      } catch {
        // Ignore a malformed event; the next vote will send fresh results.
      }
    });
    return () => {
      cancelled = true;
      source.close();
    };
  }, [slug]);

  async function vote(optionId: string) {
    setVoting(optionId);
    setError("");
    try {
      const { poll: updated } = await api.vote(slug, optionId);
      rememberVote(slug, optionId);
      setMyChoice(optionId);
      setPoll(updated);
    } catch (err) {
      const message = err instanceof Error ? err.message : "Could not record your vote";
      setError(message);
      // If the backend says we already voted (e.g. localStorage was
      // cleared), switch to the results view instead of dead-ending.
      if (message.toLowerCase().includes("already voted")) {
        setMyChoice(optionId);
        rememberVote(slug, optionId);
      }
    } finally {
      setVoting(null);
    }
  }

  if (deleted) {
    return (
      <main className="poll-page">
        <div className="card empty-state">
          <h1>This poll was deleted</h1>
          <p className="muted">The owner removed it, so voting has ended.</p>
          <button type="button" className="btn btn-primary" onClick={() => navigate("/")}>
            Create your own poll
          </button>
        </div>
      </main>
    );
  }

  if (!poll) {
    return (
      <main className="poll-page">
        <div className="card empty-state">
          {error ? (
            <>
              <h1>Poll not found</h1>
              <p className="muted">{error}</p>
              <button type="button" className="btn btn-primary" onClick={() => navigate("/")}>
                Go to PulsePoll
              </button>
            </>
          ) : (
            <p className="muted">Loading poll…</p>
          )}
        </div>
      </main>
    );
  }

  const closed = poll.status === "closed";
  const showResults = closed || myChoice !== null;

  return (
    <main className="poll-page">
      <article className="card poll-detail">
        <div className="poll-detail-head">
          {closed ? (
            <span className="status-badge closed">Closed</span>
          ) : (
            <span className="live-badge">
              <span className={`live-dot${live ? "" : " offline"}`} />
              {live ? "Live" : "Reconnecting…"}
            </span>
          )}
          <span className="muted">
            {poll.totalVotes} {poll.totalVotes === 1 ? "vote" : "votes"}
          </span>
        </div>

        <h1>{poll.question}</h1>
        {poll.description && <p className="poll-description">{poll.description}</p>}

        {showResults ? (
          <>
            <Results poll={poll} myChoice={myChoice} />
            <p className="muted center">
              {closed
                ? "Voting has ended. These are the final results."
                : "Thanks for voting — results update live as others vote."}
            </p>
          </>
        ) : (
          <div className="vote-options">
            {poll.options.map((option) => (
              <button
                key={option.id}
                type="button"
                className="vote-option"
                disabled={voting !== null}
                onClick={() => void vote(option.id)}
              >
                <span>{option.text}</span>
                <span className="vote-cta">{voting === option.id ? "Voting…" : "Vote"}</span>
              </button>
            ))}
          </div>
        )}

        {error && <p className="form-error">{error}</p>}

        <div className="share-box">
          <p className="muted">Share this poll</p>
          <CopyLink slug={poll.slug} />
        </div>
      </article>
    </main>
  );
}
