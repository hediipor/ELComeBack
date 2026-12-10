// Everything the barber reads, in Tunisian Derja. Review it here.
export const t = {
  appName: 'رجعة',
  loading: 'استنى شوية...',

  email: 'الإيميل',
  password: 'المودباس',
  login: 'ادخل',

  scanTab: 'سكاني',
  clientsTab: 'الكليانات',

  openCamera: 'حل الكاميرا',
  scanHint: 'حط الكارت متاع الكليان قدام الكاميرا',
  cancel: 'بطل',
  cameraError: 'ما نجمناش نحلو الكاميرا. أعطي الإذن وعاود.',
  addStamp: 'زيد ختم',
  freeHaircut: 'حجامة بلاش',
  stamps: (n: number, of: number) => `${n} من ${of} أختام`,
  rewardReady: 'الكارت معبية! الحجامة هاذي بلاش.',
  stamped: 'تزاد الختم ✓',
  redeemed: 'صحة! الحجامة هاذي بلاش ✓',
  nextClient: 'كليان آخر',

  search: 'لوج على كليان',
  noClients: 'مازال ما فما حتى كليان.',
  noResults: 'ما لقينا حتى كليان.',
  visits: (n: number) => `حجامات: ${n}`,
  neverCame: 'مازال ما جاش',
  today: 'جا اليوم',
  yesterday: 'جا البارح',
  daysAgo: (n: number) => (n === 2 ? 'جا عندو يومين' : n <= 10 ? `جا عندو ${n} أيام` : `جا عندو ${n} يوم`),

  retry: 'عاود جرب',
  errors: {
    bad_credentials: 'الإيميل ولا المودباس غالط.',
    bad_request: 'ثبت في المعلومات وعاود.',
    rate_limited: 'برشا محاولات. استنى دقيقة وعاود.',
    unknown_card: 'الكارت هاذي ما نعرفوهاش.',
    too_soon: 'الكليان هذا تعدى من شوية. ما تنجمش تزيد ختم قبل 6 سوايع.',
    card_full: 'الكارت معبية! الحجامة هاذي بلاش.',
    not_enough_stamps: 'مازال ما كملش الأختام.',
    network: 'ما فماش كونكسيون. عاود جرب.',
    server_error: 'صار مشكل. عاود جرب.',
  } as Record<string, string>,
};
