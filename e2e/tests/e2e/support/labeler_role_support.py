from __future__ import annotations

from tests.e2e.support import user_enforcement_support as ue


def record_consent(token: str, granted: bool, purpose: str = "CONSENT_PURPOSE_ANALYTICS"):
    return ue.call(
        f"{ue.IDENTITY}.PrivacyService/RecordConsent",
        {
            "records": [
                {"purpose": purpose, "granted": granted, "version": "e2e", "source": "account"}
            ]
        },
        token,
    )
