import { describe, expect, it } from "vitest";
import { ApiError, createApi, unwrap } from "@/lib/api/client";

function fakeFetch(status: number, body: unknown, seen: Request[] = []): typeof fetch {
  return async (input, init) => {
    seen.push(new Request(input as RequestInfo, init));
    return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  };
}

describe("api client", () => {
  it("sends the bearer token when there is one", async () => {
    const seen: Request[] = [];
    const api = createApi("http://api.test", async () => "token-123", fakeFetch(200, { data: [] }, seen));
    await unwrap(api.GET("/v1/exams"));
    expect(seen[0]?.headers.get("Authorization")).toBe("Bearer token-123");
    expect(seen[0]?.url).toBe("http://api.test/v1/exams");
  });

  it("sends no Authorization header when signed out", async () => {
    const seen: Request[] = [];
    const api = createApi("http://api.test", async () => null, fakeFetch(200, { data: [] }, seen));
    await unwrap(api.GET("/v1/exams"));
    expect(seen[0]?.headers.has("Authorization")).toBe(false);
  });

  it("turns the API's error envelope into an ApiError with field messages", async () => {
    const body = {
      error: { code: "validation_failed", message: "Check the highlighted fields.", requestId: "req-1", fields: [{ field: "firstName", message: "Enter your first name." }] },
    };
    const api = createApi("http://api.test", undefined, fakeFetch(422, body));
    const err = await unwrap(api.GET("/v1/me")).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const apiErr = err as ApiError;
    expect(apiErr.code).toBe("validation_failed");
    expect(apiErr.status).toBe(422);
    expect(apiErr.requestId).toBe("req-1");
    expect(apiErr.fields).toEqual({ firstName: "Enter your first name." });
  });

  it("keeps every message when one field has several", async () => {
    const fields = [
      { field: "options", message: "Give between two and five options." },
      { field: "options", message: "Mark exactly one option as the correct answer." },
    ];
    const api = createApi("http://api.test", undefined, fakeFetch(422, { error: { code: "validation_failed", message: "Not complete.", requestId: "req-2", fields } }));
    const err = (await unwrap(api.GET("/v1/me")).catch((e: unknown) => e)) as ApiError;
    expect(err.problems).toEqual(fields);
    expect(err.fields).toEqual({ options: "Mark exactly one option as the correct answer." });
  });

  it("reports a failed connection as a network error, not a crash", async () => {
    const api = createApi("http://api.test", undefined, async () => {
      throw new TypeError("fetch failed");
    });
    const err = (await unwrap(api.GET("/v1/exams")).catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe("network");
    expect(err.message).toMatch(/offline/);
  });

  it("does not trust an error body of the wrong shape", async () => {
    const api = createApi("http://api.test", undefined, fakeFetch(500, { oops: true }));
    const err = (await unwrap(api.GET("/v1/exams")).catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe("internal");
  });
});
