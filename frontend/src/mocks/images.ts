type StoredImage = {
    input: File;
    output: Blob | null;
};

export const mockImages = new Map<string, StoredImage>();