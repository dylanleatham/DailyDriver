from claude_fakes import FakeClaude, model

from dailydriver_populate.providers.claude_code import ClaudeCodeProvider


def test_same_model_name_across_brands_all_yielded() -> None:
    fake = FakeClaude(
        {
            "Chevrolet": [model("Suburban"), model("Tahoe")],
            "GMC": [model("Suburban")],
        }
    )
    cars = list(ClaudeCodeProvider(runner=fake).cars())
    assert sorted(c.slug for c in cars) == [
        "chevrolet-suburban",
        "chevrolet-tahoe",
        "gmc-suburban",
    ]
    assert len(cars) == 3
    assert len(fake.detail_calls()) == 3
