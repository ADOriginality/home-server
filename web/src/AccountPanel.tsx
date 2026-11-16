import { useState, type FormEvent } from "react";
import { errorMessage } from "./api";
import { changePassword } from "./auth";
import { Button, Card, Field } from "./ui";

export default function AccountPanel() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await changePassword(current, next);
      setMsg({ ok: true, text: "Password changed. Other devices were signed out." });
      setCurrent("");
      setNext("");
    } catch (err) {
      setMsg({ ok: false, text: errorMessage(err) });
    }
  };
  return (
    <Card title="Change your password">
      <form onSubmit={submit} className="space-y-3">
        <Field label="Current password" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required />
        <Field label="New password (12+ characters)" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} required />
        {msg && <p className={msg.ok ? "text-green-400" : "text-red-400"}>{msg.text}</p>}
        <Button type="submit">Change password</Button>
      </form>
    </Card>
  );
}
