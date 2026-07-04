import { authedRequest } from "@/shared/api/authed-client";
import { pathParam } from "@/shared/api/http-client";
import type { PagePayload } from "@/shared/api/common.types";
import type {
  CodeRepositoryView,
  CreateCodeRepositoryRequest,
  UpdateCodeRepositoryRequest,
  RepositoryIndexView,
  TriggerIndexRequest,
  SearchCodeRequest,
  SearchCodeResponse,
} from "@/features/admin/api/codebase.types";
import { normalizeAdminPagePayload, type AdminPageOptions } from "./shared";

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
  const data = await authedRequest<PagePayload<CodeRepositoryView>>(
    `/api/v1/code-repositories?${params.toString()}`,
    { accessToken },
  );
  return normalizeAdminPagePayload(data);
}

export async function createCodeRepository(
  accessToken: string,
  payload: CreateCodeRepositoryRequest,
): Promise<CodeRepositoryView> {
  return authedRequest<CodeRepositoryView>("/api/v1/code-repositories", {
    method: "POST",
    accessToken,
    body: payload,
  });
}

export async function updateCodeRepository(
  accessToken: string,
  id: string,
  payload: UpdateCodeRepositoryRequest,
): Promise<CodeRepositoryView> {
  return authedRequest<CodeRepositoryView>(
    `/api/v1/code-repositories/${pathParam(id)}`,
    { method: "PATCH", accessToken, body: payload },
  );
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

// ---------------------------------------------------------------------------
// Indexes
// ---------------------------------------------------------------------------

export async function listCodeRepositoryIndexes(
  accessToken: string,
  repoID: string,
): Promise<RepositoryIndexView[]> {
  return authedRequest<RepositoryIndexView[]>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes`,
    { accessToken },
  );
}

export async function triggerCodeRepositoryIndex(
  accessToken: string,
  repoID: string,
  payload: TriggerIndexRequest,
): Promise<RepositoryIndexView> {
  return authedRequest<RepositoryIndexView>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes`,
    { method: "POST", accessToken, body: payload },
  );
}

export async function getCodeRepositoryIndex(
  accessToken: string,
  repoID: string,
  branch: string,
): Promise<RepositoryIndexView> {
  return authedRequest<RepositoryIndexView>(
    `/api/v1/code-repositories/${pathParam(repoID)}/indexes/${pathParam(branch)}`,
    { accessToken },
  );
}

// ---------------------------------------------------------------------------
// Search
// ---------------------------------------------------------------------------

export async function searchCodeRepository(
  accessToken: string,
  repoID: string,
  payload: SearchCodeRequest,
): Promise<SearchCodeResponse> {
  return authedRequest<SearchCodeResponse>(
    `/api/v1/code-repositories/${pathParam(repoID)}/search`,
    { method: "POST", accessToken, body: payload },
  );
}
