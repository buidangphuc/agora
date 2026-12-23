_unverified_claims = 0


def record_unverified_claim() -> None:
    global _unverified_claims
    _unverified_claims += 1


def reset() -> None:
    global _unverified_claims
    _unverified_claims = 0


def render() -> str:
    return (
        "# HELP chat_unverified_claim_total Completed chat replies asserting "
        "warranty, authenticity or returns\n"
        "# TYPE chat_unverified_claim_total counter\n"
        f"chat_unverified_claim_total {_unverified_claims}\n"
    )
