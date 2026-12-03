#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$repo/backend/go"
go test -count=1 -v ./internal/service/chat_service -run '^(TestMCPPlanEvaluatesTwoDependentStepsWithSeparateApproval|TestMCPApprovalIsBoundToDraftAndSingleUse|TestSelectedSkillNarrowsMCPTools|TestBuildSnapshotCombinesSelectedSkillAndOwnerMemory)$'
go test -count=1 -v ./internal/service/orchestration -run '^TestRetrieveDocumentsFindsRelevantPassageWithCitation$'
go test -count=1 -v ./server/http/gateway/web/handler/chat -run '^(TestScheduleClaimsOccurrenceAndWaitsForMCP|TestFeedbackOnlyChangesAssistantMessageInSameSession)$'
