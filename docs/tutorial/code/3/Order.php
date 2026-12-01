<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\OrderFactory;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * @property int $id
 * @property int $team_id
 * @property string $status
 * @property int $total_cents
 * @property string $currency
 */
#[Fillable(['team_id', 'status', 'total_cents', 'currency'])]
final class Order extends Model
{
    /** @use HasFactory<OrderFactory> */
    use HasFactory;

    public const array STATUSES = ['pending', 'paid', 'shipped', 'cancelled'];

    public const array CURRENCIES = ['EUR', 'GBP', 'USD'];

    /** @var array<string, mixed> */
    protected $attributes = ['status' => 'pending'];

    /** @return BelongsTo<Team, $this> */
    public function team(): BelongsTo
    {
        return $this->belongsTo(Team::class);
    }
}
