"""Wikipedia 优先，按资料可用性回退百度百科和其他公开搜索。

- 连接故障冷却 15 秒，封禁和限流默认冷却 10 分钟。
- 国际来源共用时间预算，到点不再启动下一来源。
- standard 需要至少 4000 字、两篇文档及两个域名。limited 需要至少 1500 字及一篇文档。
- 以 canonical URL 去重，最多保留 10 篇文档。
"""
from __future__ import annotations

import time
from urllib.parse import urlparse

from app.services.research_provider import (
    EvidenceLevel,
    ResearchAttempt,
    ResearchDocument,
    ResearchError,
    ResearchProvider,
    ResearchReport,
)

DEFAULT_GLOBAL_BUDGET_SECONDS = 6
DEFAULT_CIRCUIT_BREAKER_SECONDS = 600
TRANSIENT_COOLDOWN_SECONDS = 15
MAX_DOCUMENTS = 10
WARNING_GLOBAL_UNREACHABLE = "国际资料源当前不可达，草稿仅基于国内公开资料"

UNREACHABLE_STATUSES = frozenset({"unavailable", "blocked"})


def classify_evidence(documents: list[ResearchDocument]) -> EvidenceLevel:
    characters = sum(len(doc.excerpt) for doc in documents)
    domains = len({urlparse(doc.url).hostname for doc in documents if doc.url})
    if characters >= 4000 and len(documents) >= 2 and domains >= 2:
        return EvidenceLevel.STANDARD
    if characters >= 1500 and len(documents) >= 1:
        return EvidenceLevel.LIMITED
    return EvidenceLevel.INSUFFICIENT


def _canonical_url(url: str) -> str:
    parsed = urlparse(url)
    return f"{parsed.scheme.lower()}://{parsed.netloc.lower()}{parsed.path}".rstrip("/")


def _contains_cjk(subject: str) -> bool:
    return any("一" <= ch <= "鿿" for ch in subject)


class _RealClock:
    def now(self) -> float:
        return time.monotonic()


class _CircuitBreaker:
    """Pause a source after a connection failure or an explicit access block."""

    def __init__(self, clock, open_seconds: float):
        self.clock = clock
        self.open_seconds = open_seconds
        self._retry_at: dict[str, float] = {}

    def open(self, provider_id: str, *, blocked: bool) -> None:
        cooldown = self.open_seconds if blocked else min(
            TRANSIENT_COOLDOWN_SECONDS, self.open_seconds
        )
        deadline = self.clock.now() + cooldown
        self._retry_at[provider_id] = max(deadline, self._retry_at.get(provider_id, deadline))

    def is_open(self, provider_id: str) -> bool:
        return self.clock.now() < self._retry_at.get(provider_id, float("-inf"))


class ResearchOrchestrator(ResearchProvider):
    """按可用证据顺序查询资料源，并分别冷却不可达来源。"""

    provider_id = "orchestrator"

    def __init__(
        self,
        domestic,
        global_providers,
        clock=None,
        global_budget_seconds: float = DEFAULT_GLOBAL_BUDGET_SECONDS,
        circuit_breaker_seconds: float = DEFAULT_CIRCUIT_BREAKER_SECONDS,
        *,
        primary: ResearchProvider | None = None,
    ) -> None:
        self.primary = primary
        self.domestic = list(domestic)
        self.global_providers = list(global_providers)
        self.clock = clock or _RealClock()
        self.global_budget_seconds = global_budget_seconds
        self.breaker = _CircuitBreaker(self.clock, circuit_breaker_seconds)
        self.last_report: ResearchReport | None = None

    def collect(
        self,
        subject: str,
        brief: str,
        locale: str = "zh-CN",
        credentials=None,
    ) -> ResearchReport:
        report = self.collect_report_without_raising(subject, brief, locale, credentials)
        if report.evidence_level is not EvidenceLevel.INSUFFICIENT:
            return report
        if any(
            a.status in UNREACHABLE_STATUSES or a.status == "circuit_open"
            for a in report.attempts
        ):
            raise ResearchError(
                code="research_provider_unavailable",
                message="公开资料源当前不可用，请稍后重试",
                retryable=True,
                attempts=report.attempts,
            )
        raise ResearchError(
            code="research_insufficient_evidence",
            message="找到的有效公开资料过少，请补充人物全名、领域或更明确的目标",
            retryable=False,
            attempts=report.attempts,
        )

    def collect_report_without_raising(
        self,
        subject: str,
        brief: str,
        locale: str = "zh-CN",
        credentials=None,
    ) -> ResearchReport:
        report = self._collect_report(subject, brief, locale, credentials)
        self.last_report = report
        return report

    def _collect_report(
        self,
        subject: str,
        brief: str,
        locale: str,
        credentials,
    ) -> ResearchReport:
        attempts: list[ResearchAttempt] = []
        documents: list[ResearchDocument] = []
        global_attempts: list[ResearchAttempt] = []
        budget_seconds = self.global_budget_seconds
        if self.primary is not None:
            started = self.clock.now()
            global_attempts.extend(
                self._run_provider(self.primary, subject, brief, locale, credentials, attempts, documents)
            )
            budget_seconds -= self.clock.now() - started
            needs_image = "头像" in brief or "avatar" in brief.lower()
            if (
                classify_evidence(documents) is not EvidenceLevel.INSUFFICIENT
                and (not needs_image or any(doc.image_url for doc in documents))
            ):
                return self._finish(documents, attempts, global_attempts, [])

        domestic = self.domestic
        if not locale.startswith("zh"):
            domestic = [
                provider for provider in self.domestic
                if provider.provider_id == "baidu_baike"
                and (self.primary is not None or _contains_cjk(subject))
            ]
        domestic_attempts = self._run_lane(
            domestic, subject, brief, locale, credentials, attempts, documents
        )
        if classify_evidence(documents) is EvidenceLevel.INSUFFICIENT:
            global_attempts.extend(
                self._run_global_budgeted(
                    subject, brief, locale, credentials, attempts, documents, budget_seconds
                )
            )
        return self._finish(documents, attempts, global_attempts, domestic_attempts)

    def _finish(
        self,
        documents: list[ResearchDocument],
        attempts: list[ResearchAttempt],
        global_attempts: list[ResearchAttempt],
        domestic_attempts: list[ResearchAttempt],
    ) -> ResearchReport:
        documents = self._dedupe_and_cap(documents)
        warnings: list[str] = []
        domestic_has_evidence = any(
            a.status == "ok" and a.accepted > 0 for a in domestic_attempts
        )
        global_unreachable = bool(global_attempts) and all(
            a.status in UNREACHABLE_STATUSES or a.status == "circuit_open"
            for a in global_attempts
        )
        if domestic_has_evidence and global_unreachable:
            warnings.append(WARNING_GLOBAL_UNREACHABLE)
        return ResearchReport(
            documents=documents,
            attempts=attempts,
            evidence_level=classify_evidence(documents),
            warnings=warnings,
        )

    def _run_lane(
        self,
        providers,
        subject: str,
        brief: str,
        locale: str,
        credentials,
        attempts: list[ResearchAttempt],
        documents: list[ResearchDocument],
    ) -> list[ResearchAttempt]:
        added: list[ResearchAttempt] = []
        for provider in providers:
            added.extend(
                self._run_provider(provider, subject, brief, locale, credentials, attempts, documents)
            )
            if classify_evidence(documents) is not EvidenceLevel.INSUFFICIENT:
                break
        return added

    def _run_global_budgeted(
        self,
        subject: str,
        brief: str,
        locale: str,
        credentials,
        attempts: list[ResearchAttempt],
        documents: list[ResearchDocument],
        budget_seconds: float,
    ) -> list[ResearchAttempt]:
        added: list[ResearchAttempt] = []
        deadline = self.clock.now() + budget_seconds
        for provider in self.global_providers:
            if self.clock.now() >= deadline:
                break
            added.extend(
                self._run_provider(provider, subject, brief, locale, credentials, attempts, documents)
            )
            if classify_evidence(documents) is not EvidenceLevel.INSUFFICIENT:
                break
        return added

    def _run_provider(
        self,
        provider,
        subject: str,
        brief: str,
        locale: str,
        credentials,
        attempts: list[ResearchAttempt],
        documents: list[ResearchDocument],
    ) -> list[ResearchAttempt]:
        if self.breaker.is_open(provider.provider_id):
            attempt = ResearchAttempt(provider.provider_id, "circuit_open", 0, 0, None)
            attempts.append(attempt)
            return [attempt]
        try:
            part = provider.collect(subject, brief, locale, credentials)
            added = part.attempts
            attempts.extend(added)
            documents.extend(part.documents)
        except ResearchError as exc:
            added = exc.attempts or [
                ResearchAttempt(provider.provider_id, "unavailable", 0, 0, exc.code)
            ]
            attempts.extend(added)
        if any(a.status in UNREACHABLE_STATUSES for a in added):
            self.breaker.open(
                provider.provider_id,
                blocked=any(a.status == "blocked" or a.reason == "http_429" for a in added),
            )
        return added

    @staticmethod
    def _dedupe_and_cap(documents: list[ResearchDocument]) -> list[ResearchDocument]:
        unique: list[ResearchDocument] = []
        seen: set[str] = set()
        for doc in documents:
            key = _canonical_url(doc.url)
            if key and key in seen:
                continue
            seen.add(key)
            unique.append(doc)
            if len(unique) >= MAX_DOCUMENTS:
                break
        return unique
