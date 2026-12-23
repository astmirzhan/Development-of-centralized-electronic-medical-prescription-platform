// Written by hand from src/backend/api/openapi.yaml. Update both together.

export type Role = "doctor" | "pharmacist" | "patient" | "admin";

export type ApiError = {
  status: number;
  code: string;
  title: string;
  detail?: string;
  details?: Record<string, unknown>;
};

export type UserProfile = {
  id: string;
  iin: string;
  phone: string;
  email?: string;
  first_name: string;
  last_name: string;
  middle_name?: string;
  roles: Role[];
  is_active: boolean;
  organization_id?: string;
};

export type TokenPair = {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_in: number;
  user: UserProfile;
};
