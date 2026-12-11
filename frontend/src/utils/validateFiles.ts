const ALLOWED_TYPES = ["image/jpeg", "image/png"];
const MAX_FILE_SIZE = 20 * 1024 * 1024;
const MAX_FILES = 200;
const MAX_BATCH_SIZE = 2 * 1024 * 1024 * 1024;

export function validateFiles(files: File[]): string | null {
    if (files.length > MAX_FILES) return "Можно загрузить не более 200 файлов";
    for (const file of files) {
        if (!ALLOWED_TYPES.includes(file.type)) return `${file.name}: неподдерживаемый формат файла`;
        if (file.size > MAX_FILE_SIZE) return `${file.name}: размер файла превышает 20 МиБ`;
    }
    const totalSize = files.reduce((sum, file) => sum + file.size, 0);
    if (totalSize > MAX_BATCH_SIZE) return "Общий размер пакета превышает 2 ГиБ";
    return null;
}