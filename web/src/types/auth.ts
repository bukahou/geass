/**
 * ========================================
 * Auth Types
 * ========================================
 */

export interface User {
  userID: number;
  username: string;
  name: string;
  avatar?: string;
  email?: string;
  emailVerified?: boolean;
  role: number;
  registrationDate?: string;
}

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  user: User;
}

export interface RegisterRequest {
  username: string;
  password: string;
  nickname?: string;
}
