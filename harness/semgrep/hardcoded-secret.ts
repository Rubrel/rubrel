export function secretFixtures(): string[] {
  // ruleid: hardcoded-secret
  const apiToken = "fixture-not-a-real-token";
  // ok: hardcoded-secret
  const tokenHeader = "Bearer";
  // ok: hardcoded-secret
  const sessionSecret = process.env.SESSION_SECRET ?? "";
  return [apiToken, tokenHeader, sessionSecret];
}
