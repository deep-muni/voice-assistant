"""What a hidden Claude session is told before it does an errand, and what it may do."""
import json

from jarvis.claude.permissions import ANY_AZURE_COMMAND, AZURE_WRITES, BY_VOICE, CHANGING_TOOLS, IRREVERSIBLE, POSTING_TOOLS
from jarvis.claude.reports import report_to
from jarvis.core.requests import shorten, speakable
from jarvis.settings import CLAUDE, HOME

MAX_NAME_CHARACTERS = 50
INSTRUCTIONS = f"""You are the hands of my voice assistant. I speak; you do the work with your tools and answer.
Messages that start with "{BY_VOICE}" come from speech recognition, so expect misheard words. If the target of a change is unclear, ask.
Your final message is read aloud, maybe after other work: one short, simple spoken sentence with only the highlight, at most twenty words, that makes clear what it is about. If you need a decision from me, add one short question at the end. I ask when I want details. No lists, markdown, code, file paths, IDs, URLs, people's names, or patient, customer or credential details.
You start in the {{repository}} repo; my other projects are under ~/workspace/development. Use the Azure CLI or the Azure MCP for Azure DevOps.
Do not change the checked out branch or my uncommitted work there unless I ask for exactly that.
Before anything that other people can see, or that cannot be undone, say what you are about to do and wait for my yes."""


def without_plugins(folder):
    """Plugins would add about fifteen thousand tokens to the start of every session."""
    files = [HOME / ".claude/settings.json", folder / ".claude/settings.json", folder / ".claude/settings.local.json"]
    names = {name for file in files if file.exists() for name in json.loads(file.read_text()).get("enabledPlugins", {})}
    return {"enabledPlugins": dict.fromkeys(sorted(names), False)}


def errand_command(task, folder, answer_file, blocked_file):
    needs_approval = [rule for rule in CHANGING_TOOLS if rule != ANY_AZURE_COMMAND] + POSTING_TOOLS + IRREVERSIBLE + AZURE_WRITES
    settings = {"permissions": {"ask": needs_approval}} | without_plugins(folder) | report_to(answer_file, blocked_file)
    return [str(CLAUDE), "--bg", "--permission-mode", "auto", "--name", f"Jarvis: {shorten(speakable(task), MAX_NAME_CHARACTERS)}",
            "--settings", json.dumps(settings), "--strict-mcp-config", "--mcp-config", str(folder / ".mcp.json"),
            "--append-system-prompt", INSTRUCTIONS.format(repository=folder.name), "--", f"{BY_VOICE} {task}"]
