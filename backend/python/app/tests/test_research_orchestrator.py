# -*- coding: utf-8 -*-
"""Research protocol + orchestrator tests (Tasks 1 & 4).

This file must keep working under the lightweight stub environment in
tests/conftest.py.
"""
import pytest

from app.services.research_orchestrator import ResearchOrchestrator
from app.services.research_provider import (
    EvidenceLevel,
    ResearchAttempt,
    ResearchDocument,
    ResearchError,
    ResearchProvider,
    ResearchReport,
)
from app.tests.conftest import FailIfCalled


def test_research_report_exposes_stage_statistics():
    report = ResearchReport(
        documents=[ResearchDocument("访谈", "https://example.com/a", "x" * 900, "interviews")],
        attempts=[ResearchAttempt("wikipedia", "ok", 1, 1, None)],
        evidence_level=EvidenceLevel.LIMITED,
        warnings=["仅找到一个独立来源"],
    )
    assert report.total_characters == 900
    assert report.domain_count == 1
    assert report.attempts[0].provider == "wikipedia"


def test_research_error_has_stable_machine_fields():
    error = ResearchError(
        code="research_search_blocked",
        message="公开搜索暂时限制了自动访问，请稍后重试",
        retryable=True,
        attempts=[],
    )
    assert error.stage == "research"
    assert error.retryable is True


class FakeClock:
    def __init__(self):
        self._now = 1000.0

    def now(self):
        return self._now

    def advance(self, seconds):
        self._now += seconds


class StubProvider(ResearchProvider):
    """可配置的提供者替身：固定文档、unavailable/blocked 状态或抛错。"""

    def __init__(self, name, documents=None, status="ok", reason=None):
        self.provider_id = name
        self.documents = documents or []
        self.status = status
        self.reason = reason
        self.calls = 0

    def collect(self, subject, brief, locale="zh-CN", credentials=None):
        self.calls += 1
        attempts = [ResearchAttempt(self.provider_id, self.status, 0, len(self.documents), self.reason)]
        level = (
            EvidenceLevel.STANDARD
            if len(self.documents) >= 2
            else EvidenceLevel.LIMITED
            if self.documents
            else EvidenceLevel.INSUFFICIENT
        )
        return ResearchReport(self.documents, attempts, level)


def _document(index, domain, characters):
    return ResearchDocument(
        f"doc{index}", f"https://{domain}/page{index}", "x" * characters, "reference"
    )


def fixed_baike(length=2200):
    return StubProvider(
        "baidu_baike",
        documents=[_document(0, "baike.baidu.com", length)],
    )


def timeout_provider(name):
    return StubProvider(name, status="unavailable", reason="connect_timeout")


def blocked_provider(name):
    return StubProvider(name, status="blocked", reason="challenge")


def unavailable_provider(name):
    return timeout_provider(name)


def fixed_provider(two_domains=False, total_characters=2000):
    count = 2 if two_domains else 1
    domains = ["example.com", "example.org"] if two_domains else ["example.com"]
    chars = total_characters // count
    return StubProvider(
        "fixed",
        documents=[_document(i, domains[i % len(domains)], chars) for i in range(count)],
    )


def test_zh_request_returns_limited_baike_evidence_when_global_lane_is_blocked():
    clock = FakeClock()
    report = ResearchOrchestrator(
        domestic=[fixed_baike(length=2200)],
        primary=timeout_provider("wikipedia"),
        global_providers=[blocked_provider("duckduckgo")],
        clock=clock,
        global_budget_seconds=6,
    ).collect("人物", "目标描述", "zh-CN")
    assert report.evidence_level == EvidenceLevel.LIMITED
    assert "国际资料源当前不可达，草稿仅基于国内公开资料" in report.warnings


def test_standard_domestic_evidence_skips_global_lane():
    global_provider = FailIfCalled()
    report = ResearchOrchestrator(
        domestic=[fixed_provider(two_domains=True, total_characters=5000)],
        global_providers=[global_provider],
    ).collect("人物", "目标描述", "zh-CN")
    assert report.evidence_level == EvidenceLevel.STANDARD


def test_avatar_request_keeps_wikipedia_image_with_domestic_evidence():
    wikipedia = StubProvider(
        "wikipedia",
        documents=[ResearchDocument(
            "人物", "https://wikipedia.org/person", "x" * 100,
            "reference", "https://upload.wikimedia.org/person.jpg",
        )],
    )
    report = ResearchOrchestrator(
        primary=wikipedia,
        domestic=[fixed_provider(two_domains=True, total_characters=5000)],
        global_providers=[],
    ).collect("人物", "提炼基础性格并查找头像", "zh-CN")

    assert wikipedia.calls == 1
    assert any(doc.image_url for doc in report.documents)


def test_blocked_global_provider_is_circuit_broken_for_ten_minutes():
    provider = blocked_provider("wikipedia")
    clock = FakeClock()
    orchestrator = ResearchOrchestrator(domestic=[], global_providers=[provider], clock=clock)
    orchestrator.collect_report_without_raising("A", "brief", "zh-CN")
    clock.advance(20)
    orchestrator.collect_report_without_raising("B", "brief", "zh-CN")
    assert provider.calls == 1
    assert orchestrator.last_report.attempts[-1].status == "circuit_open"


def test_all_unavailable_is_not_reported_as_insufficient_content():
    with pytest.raises(ResearchError) as captured:
        ResearchOrchestrator(
            domestic=[unavailable_provider("baidu_baike")],
            global_providers=[unavailable_provider("wikipedia")],
        ).collect("人物", "目标描述", "zh-CN")
    assert captured.value.code == "research_provider_unavailable"


def test_global_lane_accepts_wikipedia_limited_without_calling_ddg():
    wikipedia = StubProvider(
        "wikipedia",
        documents=[_document(0, "wikipedia.org", 2200)],
    )
    ddg = FailIfCalled()

    report = ResearchOrchestrator(
        domestic=[],
        global_providers=[wikipedia, ddg],
    ).collect("Paul Graham", "extract startup decisions", "en")

    assert report.evidence_level == EvidenceLevel.LIMITED


def test_wikipedia_with_enough_evidence_skips_baike():
    wikipedia = StubProvider(
        "wikipedia",
        documents=[_document(0, "wikipedia.org", 2200)],
    )
    baike = fixed_baike()
    report = ResearchOrchestrator(
        primary=wikipedia,
        domestic=[baike],
        global_providers=[],
    ).collect("人物", "目标描述", "zh-CN")

    assert report.evidence_level is EvidenceLevel.LIMITED
    assert wikipedia.calls == 1
    assert baike.calls == 0


@pytest.mark.parametrize("locale", ["zh-CN", "en"])
def test_wikipedia_timeout_falls_back_to_baike_before_other_search(locale):
    report = ResearchOrchestrator(
        primary=timeout_provider("wikipedia"),
        domestic=[fixed_baike()],
        global_providers=[FailIfCalled()],
    ).collect("Ada Lovelace", "目标描述", locale)

    assert report.evidence_level is EvidenceLevel.LIMITED
    assert [attempt.provider for attempt in report.attempts] == ["wikipedia", "baidu_baike"]


def test_rate_limit_retains_long_cooldown():
    provider = StubProvider("qianfan_web_search", status="unavailable", reason="http_429")
    clock = FakeClock()
    orchestrator = ResearchOrchestrator(domestic=[provider], global_providers=[], clock=clock)
    orchestrator.collect_report_without_raising("A", "brief", "zh-CN")
    clock.advance(20)
    orchestrator.collect_report_without_raising("B", "brief", "zh-CN")
    assert provider.calls == 1


def test_timed_out_provider_recovers_after_short_cooldown():
    clock = FakeClock()
    provider = timeout_provider("wikipedia")
    orchestrator = ResearchOrchestrator(domestic=[], global_providers=[provider], clock=clock)

    orchestrator.collect_report_without_raising("A", "brief", "en")
    clock.advance(20)
    provider.status = "ok"
    provider.documents = [_document(0, "wikipedia.org", 2200)]

    report = orchestrator.collect("B", "brief", "en")
    assert provider.calls == 2
    assert report.evidence_level is EvidenceLevel.LIMITED
