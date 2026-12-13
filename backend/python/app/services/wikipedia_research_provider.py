"""Wikipedia 官方 MediaWiki API：国际可达时的免费基线。

按 locale 选择站点，用一次查询取得最相关条目的正文和图片。
中文站无结果时回退英文站。超时和上游错误由编排层安排重试。
"""
from __future__ import annotations

from urllib.parse import quote, urlencode

import httpx

from app.services.research_provider import (
    EvidenceLevel,
    ResearchAttempt,
    ResearchDocument,
    ResearchProvider,
    ResearchReport,
)

USER_AGENT = "AlchemyFurnace/0.2 (+https://github.com/mindaxis-ai/alchemy-furnace)"

WIKI_BASE_URL = "https://{lang}.wikipedia.org/w/api.php"
MAX_EXCERPT_CHARACTERS = 4000


def _lang_for(locale: str) -> str:
    if locale.startswith("zh"):
        return "zh"
    return "en"


class _WikipediaRateLimited(Exception):
    pass


class WikipediaResearchProvider(ResearchProvider):
    """Search + plain-text extract via the official MediaWiki API."""

    provider_id = "wikipedia"

    def __init__(self, client=None, timeout: float = 4.0) -> None:
        self.client = client
        self.timeout = timeout
        self.headers = {
            "User-Agent": USER_AGENT,
            "Accept": "application/json",
        }

    def collect(
        self,
        subject: str,
        brief: str,
        locale: str = "zh-CN",
        credentials=None,
    ) -> ResearchReport:
        lang = _lang_for(locale)
        try:
            documents, discovered = self._collect_lang(lang, subject)
            if not documents and lang == "zh":
                documents, discovered = self._collect_lang("en", subject)
        except _WikipediaRateLimited:
            return ResearchReport(
                [],
                [ResearchAttempt(self.provider_id, "blocked", 0, 0, "http_429")],
                EvidenceLevel.INSUFFICIENT,
            )
        except httpx.TimeoutException:
            return ResearchReport(
                [],
                [ResearchAttempt(self.provider_id, "unavailable", 0, 0, "connect_timeout")],
                EvidenceLevel.INSUFFICIENT,
            )
        except (httpx.HTTPError, ValueError):
            return ResearchReport(
                [],
                [ResearchAttempt(self.provider_id, "unavailable", 0, 0, "http_error")],
                EvidenceLevel.INSUFFICIENT,
            )
        if not documents:
            return ResearchReport(
                [],
                [ResearchAttempt(self.provider_id, "empty", 0, 0, None)],
                EvidenceLevel.INSUFFICIENT,
            )
        return ResearchReport(
            documents,
            [ResearchAttempt(self.provider_id, "ok", discovered, len(documents), None)],
            EvidenceLevel.LIMITED if documents else EvidenceLevel.INSUFFICIENT,
        )

    def _collect_lang(self, lang: str, subject: str) -> tuple[list[ResearchDocument], int]:
        params = {
            "action": "query",
            "generator": "search",
            "gsrsearch": subject,
            "gsrlimit": 1,
            "prop": "extracts|pageimages|info",
            "explaintext": 1,
            "piprop": "thumbnail|original",
            "pithumbsize": 512,
            "inprop": "url",
            "format": "json",
        }
        response = self._get(WIKI_BASE_URL.format(lang=lang) + "?" + urlencode(params))
        if response.status_code == 429:
            raise _WikipediaRateLimited
        if response.status_code != 200:
            raise httpx.HTTPError("Wikipedia request failed")
        payload = response.json()
        if not isinstance(payload, dict) or "error" in payload:
            raise ValueError("Invalid MediaWiki response")
        pages = ((payload.get("query") or {}).get("pages") or {}).values()
        for page in pages:
            title = page.get("title", "")
            extract = (page.get("extract") or "").strip()
            if title and extract:
                url = page.get("fullurl") or f"https://{lang}.wikipedia.org/wiki/{quote(title)}"
                image = (
                    (page.get("thumbnail") or {}).get("source")
                    or (page.get("original") or {}).get("source")
                    or ""
                )
                return [
                    ResearchDocument(title, url, extract[:MAX_EXCERPT_CHARACTERS], "reference", image)
                ], 1
        return [], len(pages)

    def _get(self, url: str):
        if self.client is not None:
            return self.client.get(url, headers=self.headers)
        with httpx.Client(timeout=self.timeout, headers=self.headers) as client:
            return client.get(url)
