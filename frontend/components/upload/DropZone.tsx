'use client';

import { useCallback, useState } from 'react';
import { useDropzone } from 'react-dropzone';
import { Upload, FileText, Loader2 } from 'lucide-react';
import { documentsApi } from '@/lib/api';
import { Document } from '@/lib/types';
import { useT } from '@/lib/I18nContext';

interface DropZoneProps {
  onUploadSuccess: (doc: Document) => void;
  onUploadError?: (err: string) => void;
}

export function DropZone({ onUploadSuccess, onUploadError }: DropZoneProps) {
  const { t } = useT();
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const onDrop = useCallback(
    async (acceptedFiles: File[]) => {
      if (acceptedFiles.length === 0) return;
      const file = acceptedFiles[0];

      setUploading(true);
      setError(null);

      try {
        const doc = await documentsApi.upload(file);
        onUploadSuccess(doc);
      } catch (err) {
        const msg = err instanceof Error ? err.message : t.dropzone.uploadFailed;
        setError(msg);
        onUploadError?.(msg);
      } finally {
        setUploading(false);
      }
    },
    [onUploadSuccess, onUploadError, t],
  );

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    onDrop,
    accept: {
      'application/pdf': ['.pdf'],
      'application/msword': ['.doc'],
      'application/vnd.openxmlformats-officedocument.wordprocessingml.document': ['.docx'],
      'application/vnd.ms-powerpoint': ['.ppt'],
      'application/vnd.openxmlformats-officedocument.presentationml.presentation': ['.pptx'],
      'application/vnd.oasis.opendocument.text': ['.odt'],
      'application/vnd.oasis.opendocument.presentation': ['.odp'],
      'application/rtf': ['.rtf'],
      'text/html': ['.html', '.htm'],
      'text/markdown': ['.md'],
      'text/plain': ['.txt'],
      'image/jpeg': ['.jpg', '.jpeg'],
      'image/png': ['.png'],
    },
    maxFiles: 1,
    maxSize: 50 * 1024 * 1024,
    disabled: uploading,
  });

  return (
    <div className='w-full'>
      <div
        {...getRootProps()}
        className={`
          border-2 border-dashed rounded-2xl p-12 text-center cursor-pointer transition-all duration-200
          ${
            isDragActive
              ? 'border-violet-500 bg-violet-50'
              : 'border-gray-200 hover:border-violet-400 hover:bg-gray-50'
          }
          ${uploading ? 'opacity-70 cursor-not-allowed' : ''}
        `}
      >
        <input {...getInputProps()} />

        <div className='flex flex-col items-center gap-4'>
          {uploading ? (
            <>
              <Loader2 className='w-12 h-12 text-violet-500 animate-spin' />
              <p className='text-lg font-medium text-gray-700'>
                {t.dropzone.uploading}
              </p>
            </>
          ) : (
            <>
              <div className='w-16 h-16 bg-violet-100 rounded-2xl flex items-center justify-center'>
                <Upload className='w-8 h-8 text-violet-600' />
              </div>
              <div>
                <p className='text-lg font-semibold text-gray-800'>
                  {isDragActive ? t.dropzone.drop : t.dropzone.upload}
                </p>
                <p className='text-sm text-gray-500 mt-1'>
                  {t.dropzone.dragOrClick}
                </p>
              </div>
              <div className='flex items-center gap-2 text-xs text-gray-400'>
                <FileText className='w-4 h-4' />
                <span>{t.dropzone.formats}</span>
              </div>
            </>
          )}
        </div>
      </div>

      {error && (
        <div className='mt-3 p-3 bg-red-50 border border-red-200 rounded-lg text-sm text-red-600'>
          {error}
        </div>
      )}
    </div>
  );
}
