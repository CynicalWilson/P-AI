class PAIError(Exception):
    """Base error for the P-AI SDK."""


class HostUnavailable(PAIError):
    """The local model host could not be found, installed or started."""


class RequestFailed(PAIError):
    """The host answered with an error."""

    def __init__(self, status, message):
        super().__init__(f"HTTP {status}: {message}")
        self.status = status
        self.message = message
