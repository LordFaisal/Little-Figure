"""
Minimal example: Drive Little Figure from ANY custom Python agent, script, or local LLM (Ollama, OpenAI, Gemini, LangChain, etc.)
Zero external packages required — uses only Python's standard library!
"""

import json
import time
import urllib.request

API_URL = "http://127.0.0.1:47831/api/state"


def set_figure(status: str, bubble: str, sub_kind: str = "", agent: str = "Python Bot"):
    payload = json.dumps({
        "agent": "python-agent",
        "agent_label": agent,
        "status": status,
        "sub_kind": sub_kind,
        "bubble": bubble,
    }).encode("utf-8")

    req = urllib.request.Request(
        API_URL,
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=2) as resp:
        return json.loads(resp.read().decode("utf-8"))


if __name__ == "__main__":
    print("1) Thinking...")
    set_figure("thinking", "Reading your prompt...")
    time.sleep(2.5)

    print("2) Doing the job (coding)...")
    set_figure("working", "Refactoring api_handler.py...", sub_kind="coding")
    time.sleep(3.0)

    print("3) Requesting user action...")
    set_figure("needs_action", "Ready to run migrations — approve?")
    time.sleep(3.5)

    print("4) Task completed!")
    set_figure("done", "All done! Tests passed ✨")
