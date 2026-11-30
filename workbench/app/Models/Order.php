<?php

declare(strict_types=1);

namespace Workbench\App\Models;

use FusionStack\Laravel\Caching\FlushesResponseCache;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;
use Workbench\Database\Factories\OrderFactory;

/**
 * @property int $id
 * @property int $customer_id
 * @property string $reference
 * @property string $status
 * @property int $total_cents
 * @property string $currency
 */
final class Order extends Model
{
    use FlushesResponseCache;

    /** @use HasFactory<OrderFactory> */
    use HasFactory;

    protected $guarded = [];

    /** @return BelongsTo<Customer, $this> */
    public function customer(): BelongsTo
    {
        return $this->belongsTo(Customer::class);
    }

    protected static function newFactory(): OrderFactory
    {
        return OrderFactory::new();
    }
}
