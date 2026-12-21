import { useState } from "react";
import { api, saveSession } from "../api";
import type { User } from "../types";

interface Props {
  onAuthed: (user: User) => void;
}

/** Landing page with the signup / login card. */
export default function Landing({ onAuthed }: Props) {
  const [mode, setMode] = useState<"signup" | "login">("signup");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const session =
        mode === "signup"
          ? await api.signup(name.trim(), email.trim(), password)
          : await api.login(email.trim(), password);
      saveSession(session.token, session.user);
      onAuthed(session.user);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="landing">
      <section className="hero">
        <p className="eyebrow">Live polling, zero refresh</p>
        <h1>
          Ask the question.
          <br />
          Watch answers <span className="accent">land live.</span>
        </h1>
        <p className="hero-sub">
          Create a poll, share one link, and every vote updates the results on
          everyone&apos;s screen the instant it is cast.
        </p>
        <ol className="steps">
          <li>
            <span>1</span> Create your poll
          </li>
          <li>
            <span>2</span> Share the link
          </li>
          <li>
            <span>3</span> Watch results move live
          </li>
        </ol>
        <div className="demo-card" aria-hidden="true">
          <div className="demo-head">
            <strong>Best way to learn a new stack?</strong>
            <span className="live-badge">
              <span className="live-dot" /> Live
            </span>
          </div>
          {[
            ["Build a real project", 64],
            ["Follow a course", 23],
            ["Read the docs first", 13],
          ].map(([label, pct]) => (
            <div key={label} className="result-row">
              <div className="result-head">
                <span className="result-label">{label}</span>
                <span className="result-numbers">
                  <strong>{pct}%</strong>
                </span>
              </div>
              <div className="bar-track">
                <div className="bar-fill demo-bar" style={{ width: `${pct}%` }} />
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="card auth-card">
        <div className="auth-tabs" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={mode === "signup"}
            className={mode === "signup" ? "active" : ""}
            onClick={() => setMode("signup")}
          >
            Create account
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === "login"}
            className={mode === "login" ? "active" : ""}
            onClick={() => setMode("login")}
          >
            Log in
          </button>
        </div>

        <form onSubmit={submit} noValidate>
          {mode === "signup" && (
            <label>
              Name
              <input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Your name"
                autoComplete="name"
                required
                minLength={2}
                maxLength={60}
              />
            </label>
          )}
          <label>
            Email
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              autoComplete="email"
              required
            />
          </label>
          <label>
            Password
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={mode === "signup" ? "At least 8 characters" : "Your password"}
              autoComplete={mode === "signup" ? "new-password" : "current-password"}
              required
              minLength={8}
            />
          </label>
          {error && <p className="form-error">{error}</p>}
          <button type="submit" className="btn btn-primary btn-block" disabled={busy}>
            {busy ? "Please wait…" : mode === "signup" ? "Create account" : "Log in"}
          </button>
        </form>
        <p className="auth-note">
          {mode === "signup" ? "Already have an account? " : "New to PulsePoll? "}
          <button
            type="button"
            className="link-button"
            onClick={() => setMode(mode === "signup" ? "login" : "signup")}
          >
            {mode === "signup" ? "Log in" : "Create one"}
          </button>
        </p>
      </section>
    </main>
  );
}
