"""An in-memory approval record for an isolated development exercise."""

from dataclasses import dataclass


@dataclass
class Application:
    applicant_id: str
    status: str = "pending"
    round_number: int = 1
    return_reason: str = ""

    def return_for_changes(self, reason: str) -> None:
        if self.status != "pending" or not reason.strip():
            raise ValueError("A pending application and a reason are required")
        self.status = "returned"
        self.return_reason = reason
