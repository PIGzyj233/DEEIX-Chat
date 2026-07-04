import { authedRequest } from "@/shared/api/authed-client";
import { pathParam } from "@/shared/api/http-client";
import type { PagePayload } from "@/shared/api/common.types";
import type {
  CodeRepositoryView,
  CodeRepositoryWire,
  CreateCodeRepositoryRequest,
  PreflightCodeRepositoryRequest,
  PreflightCodeRepositoryResult,
  PreflightCodeRepositoryWireResult,
  UpdateCodeRepositoryRequest,
  RepositoryIndexView,
  RepositoryIndexWire,
  TriggerIndexRequest,
  SearchCodeRequest,
  SearchCodeResponse,
  SearchCodeWireResponse,
  CodeUnitWire,
  WikiPageWire,
  WikiPageView,
  WikiPagesResponse,
  WikiPagesWireResponse,
} from "@/features/admin/api/codebase.types";
import { normalizeAdminPagePayload, type AdminPageOptions } from "./shared";

export function normalizeCodeRepository(item: CodeRepositoryWire): CodeRepositoryView {
  return {
    id: item.id,
    name: item.name ?? "",
    description: item.description ?? "",
    remoteURL: item.remote_url ?? "",
    defaultBranch: item.default_branch ?? "main",
    allowedBranches: item.allowed_branches ?? [],
    syncStatus: item.sync_status ?? "idle",
    syncPhase: item.sync_phase ?? "",
    syncMessage: item.sync_message ?? "",
    syncError: item.sync_error ?? "",
    syncStartedAt: item.sync_started_at ?? null,
    lastSyncedAt: item.last_synced_at ?? null,
    createdAt: item.created_at ?? "",
    updatedAt: item.updated_at ?? "",
  };
}

function normalizeRepositoryIndex(item: RepositoryIndexWire): RepositoryIndexView {
  return {
    id: item.id,
    branch: item.branch ?? "",
    commitHash: item.commit_hash ?? "",
    status: item.status,
    error: item.error ?? "",
    wikiStatus: item.wiki_status ?? item.status,
    wikiError: item.wiki_error ?? "",
    semanticStatus: item.semantic_status ?? item.status,
    semanticError: item.semantic_error ?? "",
    fileCount: item.file_count ?? 0,
    unitCount: item.unit_count ?? 0,
    wikiPageCount: item.wiki_page_count ?? 0,
    modelSignature: item.model_signature ?? "",
    startedAt: item.started_at ?? "",
    completedAt: item.completed_at ?? "",
  };
}

function normalizeWikiPage(item: WikiPageWire): WikiPageView {
  return {
    pageKey: item.page_key ?? "",
    parentKey: item.parent_key ?? "",
    kind: item.kind ?? "overview",
    title: item.title ?? "",
    path: item.path ?? "",
    sortOrder: item.sort_order ?? 0,
    markdown: item.markdown ?? "",
    referencesJSON: item.references_json ?? "[]",
    score: item.score ?? 0,
    createdAt: item.created_at ?? "",
    updatedAt: item.updated_at ?? "",
  };
}

function normalizeCodeUnit(item: CodeUnitWire) {
  return {
    filePath: item.file_path ?? "",
    symbolName: item.symbol_name ?? "",
    unitType: item.unit_type ?? "file_summary",
    startLine: item.start_line ?? 0,
    endLine: item.end_line ?? 0,
    language: item.language ?? "",
    summary: item.summary ?? "",
    rawContent: item.raw_content ?? "",
    score: item.score ?? 0,
  };
}

function normalizePreflightResult(item: PreflightCodeRepositoryWireResult): PreflightCodeRepositoryResult {
  return {
    success: item.success ?? false,
    status: item.status ?? "",
    errorCode: item.error_code ?? "",
    errorMessage: item.error_message ?? "",
    latencyMS: item.latency_ms ?? 0,
    defaultBranch: item.default_branch ?? "",
    branches: item.branches ?? [],
  };
}

// ---------------------------------------------------------------------------
// Repositories
// ---------------------------------------------------------------------------

export async function listCodeRepositories(
  accessToken: string,
  options: AdminPageOptions = {},
): Promise<PagePayload<CodeRepositoryView>> {
  const page = options.page ?? 1;
  const pageSize = options.pageSize ?? 25;
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  });
  const data = await authedRequest<PagePayload<CodeRepositoryWire>>(
    `/api/v1/code-repositories?${params.toString()}`,
    { accessToken },
  );
  const pagePayload = normalizeAdminPagePayload(data);
  return {
    total: pagePayload.total,
    results: pagePayload.results.map(normalizeCodeRepository),
  };
}

export async function createCodeRepository(
  accessToken: string,
  payload: CreateCodeRepositoryRequest,
): Promise<CodeRepositoryView> {
  const data = await authedRequest<CodeRepositoryWire>("/api/v1/code-repositories", {
    method: "POST",
    accessToken,
    body: payload,
  });
  return normalizeCodeRepository(data);
}

export async function updateCodeRepository(
  accessToken: string,
  id: string,
  payload: UpdateCodeRepositoryRequest,
): Promise<CodeRepositoryView> {
  const data = await authedRequest<CodeRepositoryWire>(
    `/api/v1/code-repositories/${pathParam(id)}`,
    { method: "PATCH", accessToken, body: payload },
  );
  return normalizeCodeRepository(data);
}

export async function deleteCodeRepository(
  accessToken: string,
  id: string,
): Promise<void> {
  return authedRequest<void>(`/api/v1/code-repositories/${pathParam(id)}`, {
    method: "DELETE",
    accessToken,
  });
}

export async function syncCodeRepository(
  accessToken: string,
  id: string,
): Promise<void> {
  return authedRequest<void>(
    `/api/v1/code-repositories/${pathParam(id)}/sync`,
    { method: "POST", accessToken },
  );
}

export async function preflightCodeRepository(
  accessToken: string,
  payload: PreflightCodeRepositoryRequest,
): Promise<PreflightCodeRepositoryResult> {
  const data = await authedRequest<PreflightCodeRepositoryWireResult>(
    "/api/v1/code-repositories/preflight",
    { method: "POST", accessToken, body: payload },
  );
  return normalizePreflightResult(data);
}

// ---------------------------------------------------------------------------
// Indexes
// ---------------------------------------------------------------------------

export async function listCodeRepositoryIndexes(
  accessToken: string,
  repoID: string,
): Promise<RepositoryIndexView[]> {
  const data = await authedRequest<RepositoryIndexWire[]>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes`,
    { accessToken },
  );
  return (data ?? []).map(normalizeRepositoryIndex);
}

export async function triggerCodeRepositoryIndex(
  accessToken: string,
  repoID: string,
  payload: TriggerIndexRequest,
): Promise<RepositoryIndexView> {
  const data = await authedRequest<RepositoryIndexWire>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes`,
    { method: "POST", accessToken, body: payload },
  );
  return normalizeRepositoryIndex(data);
}

export async function getCodeRepositoryIndex(
  accessToken: string,
  repoID: string,
  branch: string,
): Promise<RepositoryIndexView> {
  const data = await authedRequest<RepositoryIndexWire>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes/${pathParam(branch)}`,
    { accessToken },
  );
  return normalizeRepositoryIndex(data);
}

// ---------------------------------------------------------------------------
// Wiki
// ---------------------------------------------------------------------------

export async function listCodeRepositoryWikiPages(
  accessToken: string,
  repoID: string,
  branch?: string,
): Promise<WikiPagesResponse> {
  const params = new URLSearchParams();
  if (branch) params.set("branch", branch);
  const suffix = params.toString() ? `?${params.toString()}` : "";
  const data = await authedRequest<WikiPagesWireResponse>(
    `/api/v1/code-repositories/${pathParam(repoID)}/wiki${suffix}`,
    { accessToken },
  );
  return {
    index: normalizeRepositoryIndex(data.index ?? { id: 0, branch: "", status: "pending" }),
    pages: (data.pages ?? []).map(normalizeWikiPage),
  };
}

export async function getCodeRepositoryWikiPage(
  accessToken: string,
  repoID: string,
  pageKey: string,
  branch?: string,
): Promise<WikiPageView> {
  const params = new URLSearchParams();
  if (branch) params.set("branch", branch);
  const suffix = params.toString() ? `?${params.toString()}` : "";
  const data = await authedRequest<WikiPageWire>(
    `/api/v1/code-repositories/${pathParam(repoID)}/wiki/${pathParam(pageKey)}${suffix}`,
    { accessToken },
  );
  return normalizeWikiPage(data);
}

// ---------------------------------------------------------------------------
// Search
// ---------------------------------------------------------------------------

export async function searchCodeRepository(
  accessToken: string,
  repoID: string,
  payload: SearchCodeRequest,
): Promise<SearchCodeResponse> {
  const data = await authedRequest<SearchCodeWireResponse>(
    `/api/v1/code-repositories/${pathParam(repoID)}/search`,
    { method: "POST", accessToken, body: payload },
  );
  return {
    mode: data.mode ?? "",
    results: (data.results ?? []).map(normalizeCodeUnit),
    wikiResults: (data.wiki_results ?? []).map(normalizeWikiPage),
    codeResults: (data.code_results ?? data.results ?? []).map(normalizeCodeUnit),
    status: data.status ?? "",
    reason: data.reason ?? "",
  };
}
