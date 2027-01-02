from datetime import date

from claude_fakes import FakeClaude, fixed_clock, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_allowed_tools_exact() -> None:
    fake = FakeClaude({"Chevrolet": [model("Corvette")]})
    list(ClaudeCodeProvider(runner=fake, clock=fixed_clock(date(2027, 1, 15))).cars())
    assert fake.calls
    for argv in fake.calls:
        assert argv.count("--allowedTools") == 1
        assert argv[argv.index("--allowedTools") + 1] == "WebSearch,WebFetch"
