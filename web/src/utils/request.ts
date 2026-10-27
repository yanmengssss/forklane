import axios, {
  AxiosError,
  type AxiosRequestConfig,
  type AxiosResponse,
} from "axios";

interface Envelope<T extends object> {
  code: number;
  data: T;
  msg: string;
}

const client = axios.create({
  baseURL: import.meta.env?.VITE_API_BASE_URL || "/api/v1",
  timeout: 15000,
});

// ApiError preserves server error metadata for conflict recovery.
export class ApiError extends Error {
  status: number;
  data: Record<string, unknown>;

  constructor(
    message: string,
    status: number,
    data: Record<string, unknown> = {},
  ) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

// ErrorMessage turns an unknown failure into a safe user-facing message.
export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : "操作失败，请重试";
}

// ValidateEnvelope checks both HTTP and body status before returning typed data.
export function validateEnvelope<T extends object>(
  response: AxiosResponse<Envelope<T>>,
): T {
  const { status, data: body } = response;
  if (
    !body ||
    body.code !== status ||
    status < 200 ||
    status >= 300 ||
    !body.data ||
    Array.isArray(body.data) ||
    typeof body.data !== "object"
  ) {
    throw new ApiError(
      body?.msg || "服务端响应格式错误",
      status,
      body?.data as Record<string, unknown>,
    );
  }
  return body.data;
}

// Send normalizes transport errors and validates the REST response.
async function send<T extends object>(config: AxiosRequestConfig): Promise<T> {
  try {
    return validateEnvelope<T>(await client.request<Envelope<T>>(config));
  } catch (error) {
    if (error instanceof ApiError) throw error;
    const transport = error as AxiosError<Envelope<Record<string, unknown>>>;
    const response = transport.response;
    const body = response?.data;
    const serverMessage = body && typeof body === "object" && typeof body.msg === "string" ? body.msg : "";
    const fallback = transport.code === "ECONNABORTED" || transport.code === "ETIMEDOUT"
      ? "请求超时，请稍后重试"
      : response ? `请求失败（HTTP ${response.status}）` : "连接中断，请稍后重试";
    throw new ApiError(
      serverMessage || fallback,
      response?.status || 0,
      body?.data,
    );
  }
}

export const request = {
  // Get retrieves a resource with optional query parameters.
  get<T extends object>(url: string, config?: AxiosRequestConfig) {
    return send<T>({ ...config, url, method: "get" });
  },
  // Post creates a resource using a JSON request body.
  post<T extends object>(
    url: string,
    data: unknown,
    config?: AxiosRequestConfig,
  ) {
    return send<T>({ ...config, url, data, method: "post" });
  },
  // Put replaces resource data using a JSON request body.
  put<T extends object>(
    url: string,
    data: unknown,
    config?: AxiosRequestConfig,
  ) {
    return send<T>({ ...config, url, data, method: "put" });
  },
  // Patch partially updates resource data using a JSON request body.
  patch<T extends object>(
    url: string,
    data: unknown,
    config?: AxiosRequestConfig,
  ) {
    return send<T>({ ...config, url, data, method: "patch" });
  },
  // Delete removes the resource at the given URL.
  delete<T extends object>(url: string, config?: AxiosRequestConfig) {
    return send<T>({ ...config, url, method: "delete" });
  },
  // UploadForm posts a direct OSS form without expecting the app API envelope.
  async uploadForm(url: string, form: FormData) {
    try {
      const response = await axios.post(url, form, { timeout: 60000 });
      if (response.status < 200 || response.status >= 300)
        throw new ApiError("图片上传失败", response.status);
      return response.data;
    } catch (error) {
      if (error instanceof ApiError) throw error;
      throw new ApiError(
        "图片上传失败",
        (error as AxiosError).response?.status || 0,
      );
    }
  },
};
