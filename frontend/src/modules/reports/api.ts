/** Report, catalogue, review and per-organisation settings API owned by this module. */

import { api } from "@/platform/api/client";
import type {
  AdminReportDetailDTO,
  AdminReportListItemDTO,
  ImportResultDTO,
  MutationDTO,
  ProductDTO,
  ProductCreateDTO,
  ProductUpdateDTO,
  ReportSettingsDTO,
  SummaryDTO,
  ReportSaveDTO,
  MonthDaysDTO,
  DayReportDTO,
  DailyReportListItemDTO,
  MissedStoreDTO,
  DayOffDTO,
} from "@/platform/api/types";


export const reportsApi = {
  summary: (params: { period: string; submitted_only: boolean; day?: string }) =>
    api.get<SummaryDTO>("/api/v1/admin/summary", {
      params: params.day ? { day: params.day, submitted_only: params.submitted_only } : { period: params.period, submitted_only: params.submitted_only },
    }),
  missedDays: (period: string) => api.get<MissedStoreDTO[]>("/api/v1/admin/missed-days", { params: { period } }),
  daysOff: (period: string) => api.get<DayOffDTO[]>("/api/v1/admin/days-off", { params: { period } }),
  /** Mark dates as not worked (store_id omitted: every division); also clears the missed marks of those days. */
  addDaysOff: (input: { from: string; to?: string; store_id?: number; note?: string }) =>
    api.post<{ added: number; cleared: number }>("/api/v1/admin/days-off", input),
  removeDayOff: (storeId: number, day: string) => api.delete<{ message: string }>("/api/v1/admin/days-off", { params: { store_id: storeId, day } }),
  dailyReports: (day: string) => api.get<DailyReportListItemDTO[]>("/api/v1/admin/daily-reports", { params: { day } }),
  reportDays: (reportId: string) => api.get<MonthDaysDTO>(`/api/v1/admin/reports/${encodeURIComponent(reportId)}/days`),
  reportDay: (reportId: string, day: string) =>
    api.get<DayReportDTO>(`/api/v1/admin/reports/${encodeURIComponent(reportId)}/days/${encodeURIComponent(day)}`),
  setReportDayStatus: (reportId: string, day: string, status: "draft" | "submitted") =>
    api.patch<DayReportDTO>(`/api/v1/admin/reports/${encodeURIComponent(reportId)}/days/${encodeURIComponent(day)}`, { status }),

  reportList: (period: string) =>
    api.get<AdminReportListItemDTO[]>("/api/v1/admin/reports", { params: { period } }),
  reportDetail: (reportId: string) =>
    api.get<AdminReportDetailDTO>(`/api/v1/admin/reports/${encodeURIComponent(reportId)}`),

  storeDays: (period: string) => api.get<MonthDaysDTO>(`/api/v1/store/reports/${encodeURIComponent(period)}/days`),
  storeDay: (period: string, day: string) =>
    api.get<DayReportDTO>(`/api/v1/store/reports/${encodeURIComponent(period)}/days/${encodeURIComponent(day)}`),
  saveStoreDay: (period: string, day: string, payload: ReportSaveDTO) =>
    api.put<DayReportDTO>(`/api/v1/store/reports/${encodeURIComponent(period)}/days/${encodeURIComponent(day)}`, payload),

  products: () => api.get<ProductDTO[]>("/api/v1/admin/products"),
  createProduct: (payload: ProductCreateDTO) => api.post<ProductDTO>("/api/v1/admin/products", payload),
  updateProduct: (id: number, payload: ProductUpdateDTO) =>
    api.put<ProductDTO>(`/api/v1/admin/products/${id}`, payload),
  updateProductPrice: (id: number, price: string) =>
    api.put<ProductDTO>(`/api/v1/admin/products/${id}/price`, { price }),
  deleteProduct: (id: number) => api.delete<MutationDTO>(`/api/v1/admin/products/${id}`),
  restoreProduct: (id: number) => api.post<MutationDTO>(`/api/v1/admin/products/${id}/restore`),
  importProducts: (formData: FormData) =>
    api.upload<ImportResultDTO>("/api/v1/admin/products/import", formData),

  reportSettings: () => api.get<ReportSettingsDTO[]>("/api/v1/reports/settings"),
  setCalculationEnabled: (organisationId: number, enabled: boolean) =>
    api.put<ReportSettingsDTO>(`/api/v1/reports/settings/${organisationId}`, { calculation_enabled: enabled }),

  summaryExcelUrl: (period: string, submittedOnly: boolean, day?: string) =>
    `/api/v1/admin/summary.xlsx?${day ? `day=${encodeURIComponent(day)}` : `period=${encodeURIComponent(period)}`}${submittedOnly ? "&submitted_only=true" : ""}`,
};
