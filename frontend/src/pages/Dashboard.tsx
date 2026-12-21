import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import CopyLink from "../components/CopyLink";
import type { Poll, User } from "../types";

interface Props {
  user: User;
  navigate: (path: string) => void;
}

const MAX_OPTIONS = 6;

/** Logged-in home: create polls and manage the ones you own. */
export default function Dashboard({ user, navigate }: Props) {
  const [polls, setPolls] = useState<Poll[] | null>(null);
  const [loadError, setLoadError] = useState("");

  const [question, setQuestion] = useState("");
  const [description, setDescription] = useState("");
  const [options, setOptions] = useState<string[]>(["", ""]);
  const [formError, setFormError] = useState("");
  const [creating, setCreating] = useState(false);
  const [justCreated, setJustCreated] = useState<Poll | null>(null);

  const load = useCallback(async () => {
    try {
      const { polls } = await api.myPolls();
      setPolls(polls);
      setLoadError("");
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : "Could not load your polls");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function setOption(index: number, value: string) {
    setOptions((prev) => prev.map((o, i) => (i === index ? value : o)));
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    const cleaned = options.map((o) => o.trim()).filter(Boolean);
    if (question.trim().length < 5) {
      setFormError("Question must be at least 5 characters.");
      return;
    }
    if (cleaned.length < 2) {
      setFormError("Add at least two options.");
      return;
    }
    setCreating(true);
    try {
      const { poll } = await api.createPoll(question.trim(), description.trim(), cleaned);
      setJustCreated(poll);
      setQuestion("");
      setDescription("");
      setOptions(["", ""]);
      await load();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : "Could not create poll");
    } finally {
      setCreating(false);
    }
  }

  async function toggleStatus(poll: Poll) {
    try {
      const { poll: updated } =
        poll.status === "open" ? await api.closePoll(poll.slug) : await api.reopenPoll(poll.slug);
      setPolls((prev) => prev?.map((p) => (p.slug === updated.slug ? updated : p)) ?? prev);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : "Could not update poll");
    }
  }

  async function remove(poll: Poll) {
    if (!window.confirm(`Delete "${poll.question}" and all its votes?`)) return;
    try {
      await api.deletePoll(poll.slug);
      setPolls((prev) => prev?.filter((p) => p.slug !== poll.slug) ?? prev);
      if (justCreated?.slug === poll.slug) setJustCreated(null);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : "Could not delete poll");
    }
  }

  return (
    <main className="dashboard">
      <div className="dashboard-head">
        <h1>Hi, {user.name.split(" ")[0]}</h1>
        <p className="muted">Create a poll and share the link with your audience.</p>
      </div>

      <section className="card create-card">
        <h2>Create a poll</h2>
        <form onSubmit={create} noValidate>
          <label>
            Question
            <input
              value={question}
              onChange={(e) => setQuestion(e.target.value)}
              placeholder="What should we build next?"
              maxLength={200}
              required
            />
          </label>
          <label>
            Description <span className="muted">(optional)</span>
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Add a little context for voters"
              maxLength={500}
              rows={2}
            />
          </label>
          <fieldset className="options-fieldset">
            <legend>Options</legend>
            {options.map((option, i) => (
              <div key={i} className="option-input-row">
                <input
                  value={option}
                  onChange={(e) => setOption(i, e.target.value)}
                  placeholder={`Option ${i + 1}`}
                  maxLength={80}
                  aria-label={`Option ${i + 1}`}
                />
                {options.length > 2 && (
                  <button
                    type="button"
                    className="btn btn-ghost btn-small"
                    onClick={() => setOptions(options.filter((_, j) => j !== i))}
                    aria-label={`Remove option ${i + 1}`}
                  >
                    Remove
                  </button>
                )}
              </div>
            ))}
            {options.length < MAX_OPTIONS && (
              <button
                type="button"
                className="btn btn-ghost btn-small"
                onClick={() => setOptions([...options, ""])}
              >
                + Add option
              </button>
            )}
          </fieldset>
          {formError && <p className="form-error">{formError}</p>}
          <button type="submit" className="btn btn-primary" disabled={creating}>
            {creating ? "Creating…" : "Create poll"}
          </button>
        </form>

        {justCreated && (
          <div className="created-box">
            <strong>Your poll is live.</strong>
            <p className="muted">Share this link — results update in real time.</p>
            <CopyLink slug={justCreated.slug} />
            <button
              type="button"
              className="link-button"
              onClick={() => navigate(`/p/${justCreated.slug}`)}
            >
              Open poll page →
            </button>
          </div>
        )}
      </section>

      <section className="my-polls">
        <h2>Your polls</h2>
        {loadError && <p className="form-error">{loadError}</p>}
        {polls === null && !loadError && <p className="muted">Loading your polls…</p>}
        {polls !== null && polls.length === 0 && (
          <div className="card empty-state">
            <p>No polls yet.</p>
            <p className="muted">Create your first one above and share the link.</p>
          </div>
        )}
        <div className="poll-grid">
          {polls?.map((poll) => (
            <article key={poll.slug} className="card poll-card">
              <div className="poll-card-head">
                <span className={`status-badge ${poll.status}`}>
                  {poll.status === "open" ? "Open" : "Closed"}
                </span>
                <span className="muted">
                  {poll.totalVotes} {poll.totalVotes === 1 ? "vote" : "votes"}
                </span>
              </div>
              <h3>{poll.question}</h3>
              <p className="muted poll-meta">
                {poll.options.length} options ·{" "}
                {new Date(poll.createdAt).toLocaleDateString(undefined, {
                  day: "numeric",
                  month: "short",
                  year: "numeric",
                })}
              </p>
              <div className="poll-actions">
                <CopyLink slug={poll.slug} compact />
                <button
                  type="button"
                  className="btn btn-ghost btn-small"
                  onClick={() => navigate(`/p/${poll.slug}`)}
                >
                  Open
                </button>
                <button
                  type="button"
                  className="btn btn-ghost btn-small"
                  onClick={() => void toggleStatus(poll)}
                >
                  {poll.status === "open" ? "Close" : "Reopen"}
                </button>
                <button
                  type="button"
                  className="btn btn-danger btn-small"
                  onClick={() => void remove(poll)}
                >
                  Delete
                </button>
              </div>
            </article>
          ))}
        </div>
      </section>
    </main>
  );
}
