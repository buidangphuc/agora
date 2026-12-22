from __future__ import annotations

from pytest_bdd import parsers, step

from tests.e2e.support import eval_stack as st


@step(parsers.re(r"the owner of the real traces is erased after the snapshot"))
def given_owner_erased(ev):
    owners = {s.hmac_user for s in ev.seeds if not s.synthetic and s.hmac_user}
    assert len(owners) == 1, f"expected one owner of the real traces, got {len(owners)}"
    hmac = owners.pop()
    st.psql(
        "INSERT INTO eval_erased_users (user_hmac) VALUES ("
        f"{st.sql_lit(hmac)}) ON CONFLICT DO NOTHING"
    )
