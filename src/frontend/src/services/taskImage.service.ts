import api from "@/lib/api";

export interface UploadedTaskImage {
  id: string;
  /** What the instructions' <img src> holds: /task-images/<id>. */
  url: string;
}

// Task images (D-009): uploaded while the editor is open, then read back
// with the session (E-1: the CSP shows them as blob: URLs, never by
// pointing <img> at the API).
export const taskImageService = {
  upload: async (classId: string, file: File): Promise<UploadedTaskImage> => {
    const form = new FormData();
    form.append("file", file);
    return (
      await api.post<UploadedTaskImage>(`/classes/${classId}/task-images`, form, {
        headers: { "Content-Type": "multipart/form-data" },
      })
    ).data;
  },

  get: async (id: string): Promise<Blob> => (await api.get<Blob>(`/task-images/${id}`, { responseType: "blob" })).data,
};
