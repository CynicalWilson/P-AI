"""P-AI: a local LLM (Gemma 4 E2B) shared by every app on the PC.

    import pai
    ai = pai.connect(app_id="my-app", bundle_dir="pai")
    ai.chat("Hello!")
"""
from .client import NOT_IN_DOCUMENT, Answer, Choice, Client, ToolCall, connect
from .dates import find_dates, ground_dates, today_line
from .errors import HostUnavailable, PAIError, RequestFailed
from .host import home

__version__ = "0.3.0"
__all__ = ["connect", "Client", "Choice", "ToolCall", "Answer", "NOT_IN_DOCUMENT", "ground_dates", "find_dates",
           "today_line", "PAIError", "HostUnavailable", "RequestFailed", "home"]
