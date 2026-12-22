// Public configuration. These values are compiled into the browser bundle, so nothing here may
// be a secret. The auth "anon key" is a public identifier by design.
export const publicConfig = {
  apiUrl: process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080",
  authUrl: process.env.NEXT_PUBLIC_AUTH_URL ?? "http://localhost:9999",
  authAnonKey: process.env.NEXT_PUBLIC_AUTH_ANON_KEY ?? "",
  googleSignIn: process.env.NEXT_PUBLIC_GOOGLE_SIGN_IN === "true",
  phoneSignIn: process.env.NEXT_PUBLIC_PHONE_SIGN_IN === "true",
  siteUrl: process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000",
};

// Server-side rendering may reach the API by a different address (inside a container network).
export function serverApiUrl(): string {
  return process.env.API_INTERNAL_URL ?? publicConfig.apiUrl;
}
