export interface User {
  id: string;
  name: string;
  email: string;
}

export interface PollOption {
  id: string;
  text: string;
  votes: number;
}

export interface Poll {
  id: string;
  slug: string;
  question: string;
  description?: string;
  options: PollOption[];
  status: "open" | "closed";
  totalVotes: number;
  createdAt: string;
  closedAt?: string;
}
